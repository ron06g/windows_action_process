//go:build windows

package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"github.com/wailsapp/go-webview2/webviewloader"
)

// ErrRuntimeMissing signale l'absence du runtime WebView2 (integre a
// Windows 11, installable sur Windows 10). La surveillance n'en depend pas.
var ErrRuntimeMissing = errors.New("le runtime WebView2 de Microsoft est introuvable")

// RuntimeDownloadURL est la page officielle de telechargement du runtime.
const RuntimeDownloadURL = "https://developer.microsoft.com/microsoft-edge/webview2/"

// isolationArgs coupe le moteur du reseau. Livre a lui-meme, WebView2
// contacte au lancement plusieurs services Microsoft (constate par journal
// reseau : configuration et experimentations Edge avec identifiant client,
// SmartScreen avec telemetrie, rapports d'erreurs reseau) et cherche un proxy
// (WPAD). Les pages de ProcWatch, servies depuis l'executable, n'ont besoin
// d'aucune resolution de nom :
//   - host-resolver-rules : aucun nom ne se resout, rien ne peut sortir,
//     quel que soit le service qui essaie ;
//   - no-proxy-server : plus de recherche WPAD sur le reseau local ;
//   - disable-background-networking : les requetes d'arriere-plan ne sont
//     meme pas tentees.
const isolationArgs = `--host-resolver-rules="MAP * ~NOTFOUND" --no-proxy-server --disable-background-networking`

// Options parametre le gestionnaire de fenetres.
type Options struct {
	Log *slog.Logger
	// DataDir recoit le cache du moteur web. Jamais a cote de l'executable :
	// Program Files est en lecture seule et le mode portable vit sur cle USB.
	DataDir string
	// Debug active les outils de developpement et les menus du navigateur.
	Debug bool
	// BrowserArgs complete la ligne de commande du moteur (options
	// Chromium), en plus de celles qu'impose ProcWatch.
	BrowserArgs string
	// ExePath fournit l'icone des fenetres (celle de l'executable).
	ExePath string
	// OpenExternal ouvre une adresse web dans le navigateur par defaut.
	OpenExternal func(url string) error
	// ReportError presente a l'utilisateur une fenetre qui n'a pas pu
	// s'ouvrir. Appelee sur le fil de l'interface.
	ReportError func(err error)
}

// Handler traite une requete d'une page et rend les donnees de la reponse.
// Il est appele sur le fil de l'interface : un travail long doit partir dans
// une goroutine et revenir par un evenement (Window.Emit).
type Handler func(w *Window, method string, data json.RawMessage) (any, error)

// WindowSpec decrit une fenetre a ouvrir.
type WindowSpec struct {
	// Key identifie la fenetre : en rouvrir une deja ouverte la ramene au
	// premier plan. Par defaut, la page.
	Key   string
	Title string
	// Dimensions en pixels logiques (96 ppp), mises a l'echelle de l'ecran.
	Width, Height       int
	MinWidth, MinHeight int
	// NoActivate affiche la fenetre sans lui donner le focus (mesures
	// automatiques, qui ne doivent pas deranger l'utilisateur).
	NoActivate bool
	// UnsavedPrompt est la question posee quand l'utilisateur ferme la
	// fenetre alors que la page a signale des modifications non enregistrees
	// (MethodModified). Vide : aucune confirmation.
	UnsavedPrompt string
	// Flyout fait une fenetre volante, a la maniere de celles de la zone de
	// notification : sans barre de titre ni bouton dans la barre des taches,
	// au premier plan, placee contre la barre des taches pres du pointeur.
	Flyout bool
	// CloseOnDeactivate ferme la fenetre quand elle perd le focus (modifiable
	// ensuite par Window.SetCloseOnDeactivate, pour une epingle).
	CloseOnDeactivate bool
	// Placement : position et taille a l'ouverture (fenetre normale), en
	// pixels de l'ecran. Ramene sur l'ecran qu'il recouvre le plus, decale
	// si une autre fenetre occupe deja cette place ; ignore s'il n'est plus
	// visible sur aucun ecran. Nil : centree sur l'ecran du pointeur, aux
	// dimensions Width x Height.
	Placement *Placement
	// OnPlacement recoit la position et la taille de la fenetre a sa
	// fermeture (fenetre normale), pour la rouvrir de meme.
	OnPlacement func(Placement)
	// Icon est le rang de l'icone de la fenetre dans l'executable (barre de
	// titre, barre des taches) : 0, celle de l'application.
	Icon int
	// Page est le chemin de la page dans les ressources embarquees.
	Page string
	// Resource sert les ressources propres a la fenetre, demandees sous
	// LocalPrefix (images d'un document Markdown) : contenu, ou false si la
	// ressource est refusee. Le type est deduit de l'extension.
	Resource func(name string) ([]byte, bool)
	Handler  Handler
	OnReady  func(w *Window)
	OnClosed func()
}

// Manager cree les fenetres et partage entre elles un unique environnement
// WebView2, libere a la fermeture de la derniere : sans fenetre ouverte, plus
// aucun processus du moteur web ne tourne.
//
// Toutes ses methodes s'appellent depuis le fil de la boucle de messages.
type Manager struct {
	opts   Options
	log    *slog.Logger
	assets fs.FS

	env        com
	envPending bool
	windows    map[string]*Window

	runtimeVersion string
	// icons : icones grande et petite de l'executable, par rang, chargees a
	// la premiere fenetre qui les demande et gardees ensuite.
	icons map[int][2]win.HICON
}

// NewManager prepare le gestionnaire. Rien n'est charge avant la premiere
// ouverture de fenetre.
func NewManager(opts Options) *Manager {
	if opts.Log == nil {
		opts.Log = slog.Default()
	}
	callbackLog.Store(opts.Log)
	return &Manager{
		opts:    opts,
		log:     opts.Log,
		assets:  Assets(),
		windows: map[string]*Window{},
	}
}

// RuntimeVersion rend la version du runtime WebView2 installe.
func (m *Manager) RuntimeVersion() (string, error) {
	if m.runtimeVersion != "" {
		return m.runtimeVersion, nil
	}
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || v == "" {
		if err == nil {
			err = errors.New("version vide")
		}
		return "", fmt.Errorf("%w (%v)", ErrRuntimeMissing, err)
	}
	m.runtimeVersion = v
	return v, nil
}

// DataDir rend le dossier de donnees du moteur web.
func (m *Manager) DataDir() string { return m.opts.DataDir }

// iconsAt rend les icones de rang index de l'executable ; celles de
// l'application si ce rang n'existe pas (executable compile sans les icones
// des types).
func (m *Manager) iconsAt(index int) (large, small win.HICON) {
	if m.icons == nil {
		m.icons = map[int][2]win.HICON{}
	}
	if ic, ok := m.icons[index]; ok {
		return ic[0], ic[1]
	}
	large, small = exeIcons(m.opts.ExePath, index)
	if large == 0 && small == 0 && index != 0 {
		large, small = m.iconsAt(0)
	}
	m.icons[index] = [2]win.HICON{large, small}
	return large, small
}

// Open ouvre une fenetre, ou ramene au premier plan celle qui porte deja la
// meme cle. L'affichage de la page est asynchrone : OnReady signale la fin
// du chargement.
func (m *Manager) Open(spec WindowSpec) (*Window, error) {
	if spec.Key == "" {
		spec.Key = spec.Page
	}
	if w := m.windows[spec.Key]; w != nil {
		w.Focus()
		return w, nil
	}
	if _, err := m.RuntimeVersion(); err != nil {
		return nil, err
	}
	// La page peut porter un fragment (options.html#idealist) : il ne fait
	// pas partie du nom de fichier.
	file, _, _ := strings.Cut(spec.Page, "#")
	if _, err := fs.Stat(m.assets, file); err != nil {
		return nil, fmt.Errorf("page %q absente des ressources : %w", spec.Page, err)
	}

	w, err := newWindow(m, spec)
	if err != nil {
		return nil, err
	}
	m.windows[spec.Key] = w

	if m.env.valid() {
		w.createController(m.env)
	} else {
		m.requestEnvironment()
	}
	return w, nil
}

// Find rend la fenetre ouverte sous cette cle, ou nil.
func (m *Manager) Find(key string) *Window { return m.windows[key] }

// Close demande la fermeture de la fenetre portant cette cle.
func (m *Manager) Close(key string) {
	if w := m.windows[key]; w != nil {
		w.Close()
	}
}

// OpenCount rend le nombre de fenetres ouvertes.
func (m *Manager) OpenCount() int { return len(m.windows) }

// CloseAll detruit immediatement toutes les fenetres et libere le moteur.
// Prevu pour l'arret de l'application, quand la boucle de messages ne tourne
// plus.
func (m *Manager) CloseAll() {
	for _, w := range m.windows {
		w.destroyNow()
	}
	m.releaseEnvironment()
}

func (m *Manager) requestEnvironment() {
	if m.envPending {
		return
	}
	if err := os.MkdirAll(m.opts.DataDir, 0o700); err != nil {
		m.failWaiting(fmt.Errorf("dossier de donnees WebView2 : %w", err))
		return
	}
	m.envPending = true
	err := webviewloader.CreateCoreWebView2EnvironmentWithOptions(
		&envCompleted{m: m},
		webviewloader.WithUserDataFolder(m.opts.DataDir),
		webviewloader.WithAdditionalBrowserArguments(strings.TrimSpace(isolationArgs+" "+m.opts.BrowserArgs)))
	if err != nil {
		m.envPending = false
		m.failWaiting(fmt.Errorf("creation de l'environnement WebView2 : %w", err))
	}
}

type envCompleted struct{ m *Manager }

func (e *envCompleted) EnvironmentCompleted(code webviewloader.HRESULT, created *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	defer recoverCallback("EnvironmentCompleted")
	e.m.environmentCompleted(code, created)
	return 0
}

func (m *Manager) environmentCompleted(code webviewloader.HRESULT, created *webviewloader.ICoreWebView2Environment) {
	m.envPending = false
	if err := hresult(uintptr(uint32(code))); err != nil || created == nil {
		if err == nil {
			err = errors.New("environnement absent")
		}
		m.failWaiting(fmt.Errorf("creation de l'environnement WebView2 : %w", err))
		return
	}
	if len(m.windows) == 0 {
		// Toutes les fenetres ont ete fermees pendant la creation : la
		// reference, empruntee, n'est pas conservee.
		return
	}

	env := com{unsafe.Pointer(created)}
	env.addRef()
	m.env = env
	m.log.Debug("environnement WebView2 cree", "dossier", m.opts.DataDir)

	for _, w := range m.windows {
		if w.state == stateWaitingEnv {
			w.createController(env)
		}
	}
}

func (m *Manager) failWaiting(err error) {
	for _, w := range m.windows {
		if w.state == stateWaitingEnv {
			w.fail(err)
		}
	}
}

func (m *Manager) windowClosed(w *Window) {
	if m.windows[w.spec.Key] == w {
		delete(m.windows, w.spec.Key)
	}
	if len(m.windows) == 0 {
		m.releaseEnvironment()
	}
}

// browserExited traite la disparition du processus principal du moteur :
// l'environnement est perdu, les fenetres sont fermees.
func (m *Manager) browserExited() {
	m.log.Warn("le processus WebView2 s'est arrete : fenetres web fermees")
	for _, w := range m.windows {
		w.Close()
	}
	m.releaseEnvironment()
}

func (m *Manager) releaseEnvironment() {
	if !m.env.valid() {
		return
	}
	m.env.release()
	m.env = com{}
	m.log.Debug("environnement WebView2 libere")
}

func (m *Manager) report(err error) {
	m.log.Error("fenetre web", "erreur", err)
	if m.opts.ReportError != nil {
		m.opts.ReportError(err)
	}
}
