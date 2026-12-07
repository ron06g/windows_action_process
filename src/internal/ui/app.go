//go:build windows

// Package ui contient toute l'interface utilisateur : fenetre principale,
// icone de notification, menu contextuel et fenetres de saisie.
//
// ProcWatch est un utilitaire d'arriere-plan : la fenetre principale existe
// des le demarrage mais reste masquee. La fermer ne fait que la masquer a
// nouveau, la surveillance se poursuit ; seul "Quitter" dans le menu de
// l'icone de notification arrete l'application.
//
// Regle absolue : tout appel a walk doit se faire depuis le fil de la boucle
// de messages. Les evenements venus du moteur (goroutine de surveillance)
// passent donc systematiquement par mw.Synchronize.
package ui

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"

	"procwatch/internal/appinfo"
	"procwatch/internal/config"
	"procwatch/internal/engine"
	"procwatch/internal/executor"
	"procwatch/internal/fileassoc"
	"procwatch/internal/hotkeys"
	"procwatch/internal/idealist"
	"procwatch/internal/platform"
	"procwatch/internal/proc"
	"procwatch/internal/webui"
)

// Deps regroupe les dependances de l'interface.
type Deps struct {
	Store  *config.Store
	Engine *engine.Engine
	Runner *executor.Runner
	Prober proc.Prober
	Log    *slog.Logger

	// LogPath et ExePath alimentent les entrees de menu correspondantes.
	LogPath string
	ExePath string
	// ConfigIsDefault indique que la configuration est a l'emplacement par
	// defaut : le demarrage automatique n'a alors pas besoin d'option -config.
	ConfigIsDefault bool

	// WebDataDir recoit le cache du moteur des fenetres web (WebView2).
	WebDataDir string
	// WebDebug active les outils de developpement des fenetres web et
	// l'entree de menu du diagnostic.
	WebDebug bool
	// WebSelfTest, s'il est positif, ouvre et ferme la fenetre de diagnostic
	// autant de fois apres le demarrage, puis quitte. Sert aux mesures.
	WebSelfTest int

	// OpenFiles sont ouverts dans les visionneuses des le demarrage.
	OpenFiles []string
	// ListenFiles accepte les fichiers transmis par une autre instance.
	ListenFiles bool
}

// App est l'application graphique.
type App struct {
	deps Deps
	mw   *walk.MainWindow
	ni   *walk.NotifyIcon
	icon *walk.Icon

	actMainWindow    *walk.Action
	actMonitoring    *walk.Action
	actNotifications *walk.Action
	actIdeaList      *walk.Action
	actOptions       *walk.Action

	rulesTV    *walk.TableView
	rulesModel *rulesModel
	statusLB   *walk.Label

	// web heberge les fenetres en HTML (WebView2). Rien n'est charge tant
	// qu'aucune n'est ouverte.
	web *webui.Manager

	// Dernier etat publie par le moteur, pour l'en-tete de la page
	// d'options, et dernier etat effectivement pousse vers elle.
	lastSnapshot engine.Snapshot
	hasSnapshot  bool
	pushedState  string

	// idea suit la fenetre IdeaList et ses fichiers.
	idea ideaListState

	// hk enregistre les raccourcis clavier ; hkStatus est leur dernier etat
	// d'enregistrement, par identifiant. hkSuspended : suspendus pendant la
	// saisie d'une combinaison dans les options.
	hk          *hotkeys.Manager
	hkStatus    map[string]hotkeys.Status
	hkSuspended bool

	// viewers suit les visionneuses ouvertes et la surveillance de leurs
	// fichiers.
	viewers viewersState

	// quitting distingue une fermeture demandee par "Quitter" d'un simple clic
	// sur la croix de la fenetre.
	quitting bool

	// balloonClick : action d'un clic sur la derniere bulle (ouvrir IdeaList
	// sur une liste modifiee ailleurs), affichee a balloonAt.
	balloonClick func()
	balloonAt    time.Time

	// ideaExt surveille les fichiers de liste pour signaler les
	// modifications exterieures ; ideaExtStop arrete sa boucle.
	ideaExt     *idealist.ExternalWatch
	ideaExtStop chan struct{}
}

// New construit l'interface. La boucle de messages n'est pas encore demarree
// et la fenetre principale est creee masquee.
func New(deps Deps) (*App, error) {
	if deps.Log == nil {
		deps.Log = slog.Default()
	}

	a := &App{deps: deps, rulesModel: &rulesModel{}}
	a.rulesModel.setEnabled = a.setRuleEnabled

	if icon, err := loadIcon(); err != nil {
		deps.Log.Warn("icone indisponible", "erreur", err)
	} else {
		a.icon = icon
	}

	a.web = webui.NewManager(webui.Options{
		Log:          deps.Log,
		DataDir:      deps.WebDataDir,
		Debug:        deps.WebDebug,
		ExePath:      deps.ExePath,
		OpenExternal: platform.OpenWithDefaultApp,
		ReportError:  func(err error) { showError(a.mw, appinfo.Name, err) },
	})

	if err := a.buildMainWindow(); err != nil {
		return nil, err
	}
	if err := a.buildTray(); err != nil {
		return nil, err
	}

	a.refreshMenu(deps.Store.Config())
	a.refreshRules()
	a.startHotkeys()
	a.refreshIdeaExternal(deps.Store.Config())
	if deps.ListenFiles {
		if err := platform.ListenFiles(func(paths []string) {
			// Appele pendant que l'autre instance attend : l'ouverture est
			// differee.
			a.mw.Synchronize(func() {
				for _, p := range paths {
					a.openViewer(p)
				}
			})
		}); err != nil {
			deps.Log.Warn("reception des fichiers d'une autre instance impossible", "erreur", err)
		}
	}

	// Types de fichiers inscrits avant les icones par type : leur icone est
	// remise a jour (hors du demarrage : l'explorateur est prevenu).
	if deps.ExePath != "" {
		go func() {
			if changed, err := fileassoc.RefreshIcons(deps.ExePath); err != nil {
				deps.Log.Warn("mise a jour des icones des types de fichiers", "erreur", err)
			} else if changed {
				deps.Log.Info("icones des types de fichiers mises a jour")
			}
		}()
	}

	return a, nil
}

// Run demarre la boucle de messages et rend la main a la fermeture.
func (a *App) Run() int {
	defer a.dispose()
	if a.deps.WebSelfTest > 0 {
		go a.runWebSelfTest(a.deps.WebSelfTest)
	}
	a.mw.Synchronize(a.notifyStarted)
	if len(a.deps.OpenFiles) > 0 {
		a.mw.Synchronize(func() {
			for _, p := range a.deps.OpenFiles {
				a.openViewer(p)
			}
		})
	}
	return a.mw.Run()
}

func (a *App) dispose() {
	a.stopIdeaExternal()
	if a.hk != nil {
		a.hk.Close()
	}
	if a.web != nil {
		a.web.CloseAll()
	}
	if a.ni != nil {
		_ = a.ni.Dispose()
		a.ni = nil
	}
}

// ---------------------------------------------------------------------------
// Fenetre principale
// ---------------------------------------------------------------------------

func (a *App) buildMainWindow() error {
	if err := (MainWindow{
		AssignTo: &a.mw,
		Title:    appinfo.Name + " - regles de surveillance",
		Icon:     iconProp(a.icon),
		Visible:  false,
		MinSize:  Size{Width: 820, Height: 380},
		Size:     Size{Width: 1040, Height: 520},
		Layout:   VBox{},
		Children: a.rulesViewChildren(),
	}).Create(); err != nil {
		return fmt.Errorf("creation de la fenetre principale : %w", err)
	}

	// Windows substitue au parametre du tout premier ShowWindow d'un processus
	// la valeur wShowWindow du STARTUPINFO fourni par le lanceur. Selon la
	// facon dont ProcWatch est demarre (cle Run, planificateur, raccourci
	// configure en "reduit"), le premier affichage demande par l'utilisateur
	// pourrait donc etre reinterprete. On consomme cet appel particulier des
	// maintenant, alors que la fenetre doit justement rester masquee.
	win.ShowWindow(a.mw.Handle(), win.SW_HIDE)

	// Fermer la fenetre ne ferme pas l'application : elle retourne dans la
	// zone de notification.
	a.mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		if a.quitting {
			return
		}
		*canceled = true
		a.hideMainWindow()
	})

	return nil
}

// showMainWindow affiche la fenetre principale et la place au premier plan.
func (a *App) showMainWindow() {
	if a.mw == nil {
		return
	}

	a.refreshRules()
	a.mw.SetVisible(true)

	handle := a.mw.Handle()
	if win.IsIconic(handle) {
		win.ShowWindow(handle, win.SW_RESTORE)
	}
	_ = a.mw.Activate()
	win.SetForegroundWindow(handle)
}

func (a *App) hideMainWindow() {
	if a.mw != nil {
		a.mw.SetVisible(false)
	}
}

// ---------------------------------------------------------------------------
// Zone de notification
// ---------------------------------------------------------------------------

func (a *App) buildTray() error {
	ni, err := walk.NewNotifyIcon(a.mw)
	if err != nil {
		return fmt.Errorf("creation de l'icone de notification : %w", err)
	}
	a.ni = ni

	if a.icon != nil {
		_ = ni.SetIcon(a.icon)
	}
	_ = ni.SetToolTip(appinfo.Name)

	// Clic gauche : action choisie dans les options (fenetre principale par
	// defaut). Pas de double-clic : le distinguer obligerait a retarder
	// chaque simple clic.
	ni.MessageClicked().Attach(a.balloonClicked)
	ni.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button != walk.LeftButton || a.quitting {
			return
		}
		switch a.deps.Store.Config().TrayLeftClick.Normalized() {
		case config.TrayOptions:
			a.showOptions()
		case config.TrayIdeaList:
			a.toggleIdeaList()
		case config.TrayNone:
		default:
			a.showMainWindow()
		}
	})

	actions := a.ni.ContextMenu().Actions()

	add := func(text string, handler func()) (*walk.Action, error) {
		act := walk.NewAction()
		if err := act.SetText(text); err != nil {
			return nil, err
		}
		if handler != nil {
			act.Triggered().Attach(handler)
		}
		if err := actions.Add(act); err != nil {
			return nil, err
		}
		return act, nil
	}
	addCheck := func(text string, handler func()) (*walk.Action, error) {
		act, err := add(text, handler)
		if err != nil {
			return nil, err
		}
		if err := act.SetCheckable(true); err != nil {
			return nil, err
		}
		return act, nil
	}
	sep := func() error { return actions.Add(walk.NewSeparatorAction()) }

	if a.actMainWindow, err = add("Ouvrir ProcWatch", a.showMainWindow); err != nil {
		return err
	}
	if _, err := add("Ajouter un suivi...", a.onAddRule); err != nil {
		return err
	}
	// Visible seulement quand IdeaList est activee (refreshMenu).
	if a.actIdeaList, err = add("IdeaList", a.toggleIdeaList); err != nil {
		return err
	}
	if _, err := add("Ouvrir un fichier...", a.showViewerDialog); err != nil {
		return err
	}
	if err := sep(); err != nil {
		return err
	}

	if a.actMonitoring, err = addCheck("Surveillance active", a.toggleMonitoring); err != nil {
		return err
	}
	if a.actNotifications, err = addCheck("Notifications", a.toggleNotifications); err != nil {
		return err
	}
	if err := sep(); err != nil {
		return err
	}

	// Le demarrage automatique se regle desormais dans la page d'options, qui
	// distingue la session courante de la machine entiere.
	if a.actOptions, err = add("Options...", a.showOptions); err != nil {
		return err
	}
	if _, err := add("Recharger la configuration", a.reloadConfig); err != nil {
		return err
	}
	if _, err := add("Editer config.json...", a.openConfig); err != nil {
		return err
	}
	if _, err := add("Ouvrir le journal...", a.openLog); err != nil {
		return err
	}
	if a.deps.WebDebug {
		if _, err := add("Diagnostic WebView2...", a.showWebDiagnostic); err != nil {
			return err
		}
	}
	if err := sep(); err != nil {
		return err
	}

	if _, err := add("A propos", a.showAbout); err != nil {
		return err
	}
	if _, err := add("Quitter", a.quit); err != nil {
		return err
	}

	return a.ni.SetVisible(true)
}

// ---------------------------------------------------------------------------
// Implementation des interfaces du moteur
// ---------------------------------------------------------------------------

// Notify implemente engine.Notifier : affiche une bulle Windows.
func (a *App) Notify(title, message string) {
	a.mw.Synchronize(func() { a.balloon(title, message, nil) })
}

// OnEngineChange recoit l'etat publie par le moteur, depuis sa goroutine.
func (a *App) OnEngineChange(snapshot engine.Snapshot) {
	a.mw.Synchronize(func() { a.applySnapshot(snapshot) })
}

// OnConfigChange est appelee apres tout enregistrement de la configuration.
func (a *App) OnConfigChange(cfg config.Config) {
	a.mw.Synchronize(func() {
		a.refreshMenu(cfg)
		if a.mw.Visible() {
			a.refreshRules()
		}
		a.pushOptionsConfig(cfg)
		a.pushLiveState()
		a.ideaListConfigChanged()
		a.refreshIdeaExternal(cfg)
		a.hk.Apply(cfg.Hotkeys)
	})
}

func (a *App) applySnapshot(s engine.Snapshot) {
	a.lastSnapshot, a.hasSnapshot = s, true
	a.pushLiveState()

	if a.ni != nil {
		state := "surveillance suspendue"
		if s.Enabled {
			state = "surveillance active"
		}
		tip := fmt.Sprintf("%s - %s\n%d regle(s) active(s), %d processus detecte(s)",
			appinfo.Name, state, s.ActiveCount(), s.RunningCount())
		if s.ListError != "" {
			tip = appinfo.Name + " - erreur de lecture des processus"
		}
		// L'infobulle systeme est limitee a 127 caracteres.
		_ = a.ni.SetToolTip(truncate(tip, 120))
	}

	// Le tableau n'est rafraichi que s'il est sous les yeux de l'utilisateur.
	if a.mw != nil && a.mw.Visible() {
		a.refreshRules()
	}
}

func (a *App) refreshMenu(cfg config.Config) {
	if a.actMonitoring != nil {
		_ = a.actMonitoring.SetChecked(cfg.MonitoringEnabled)
	}
	if a.actNotifications != nil {
		_ = a.actNotifications.SetChecked(cfg.NotificationsEnabled)
	}
	if a.actIdeaList != nil {
		_ = a.actIdeaList.SetVisible(cfg.IdeaList.Enabled)
	}

	// Rappel des raccourcis clavier des actions de ProcWatch.
	for _, m := range []struct {
		act    *walk.Action
		text   string
		action config.AppAction
	}{
		{a.actMainWindow, "Ouvrir ProcWatch", config.ActionMainWindow},
		{a.actIdeaList, "IdeaList", config.ActionIdeaList},
		{a.actMonitoring, "Surveillance active", config.ActionToggleMonitoring},
		{a.actOptions, "Options...", config.ActionOptions},
	} {
		if m.act != nil {
			_ = m.act.SetText(menuText(m.text, hotkeyHint(cfg, m.action)))
		}
	}
}

// ---------------------------------------------------------------------------
// Actions du menu
// ---------------------------------------------------------------------------

func (a *App) toggleMonitoring() {
	next := !a.deps.Store.Config().MonitoringEnabled
	if err := a.deps.Store.Update(func(c *config.Config) error {
		c.MonitoringEnabled = next
		return nil
	}); err != nil {
		showError(a.mw, "Enregistrement impossible", err)
	}
	a.refreshMenu(a.deps.Store.Config())
	a.deps.Log.Info("surveillance basculee", "active", next)
}

func (a *App) toggleNotifications() {
	next := !a.deps.Store.Config().NotificationsEnabled
	if err := a.deps.Store.Update(func(c *config.Config) error {
		c.NotificationsEnabled = next
		return nil
	}); err != nil {
		showError(a.mw, "Enregistrement impossible", err)
	}
	a.refreshMenu(a.deps.Store.Config())
}

func (a *App) reloadConfig() {
	fixes, err := a.deps.Store.Load()
	if err != nil {
		showError(a.mw, "Rechargement de la configuration", err)
		return
	}

	cfg := a.deps.Store.Config()
	message := fmt.Sprintf("Configuration rechargee.\n\n%d regle(s), %s.",
		len(cfg.Watchers), detectionSummary(cfg))
	if len(fixes) > 0 {
		message += "\n\nCorrections appliquees :\n- " + strings.Join(fixes, "\n- ")
	}
	a.refreshRules()
	showInfo(a.mw, appinfo.Name, message)
}

func (a *App) openConfig() {
	if err := platform.OpenWithDefaultApp(a.deps.Store.Path()); err != nil {
		showError(a.mw, "Ouverture de la configuration", err)
	}
}

func (a *App) openLog() {
	if a.deps.LogPath == "" {
		showWarning(a.mw, appinfo.Name, "Aucun journal n'est actif.")
		return
	}
	if _, err := os.Stat(a.deps.LogPath); os.IsNotExist(err) {
		showInfo(a.mw, appinfo.Name, "Le journal n'existe pas encore : aucun message n'a ete ecrit.\n\n"+
			"Il est desactive par defaut. Son niveau se regle dans Options, onglet Avance.")
		return
	}
	if err := platform.OpenWithDefaultApp(a.deps.LogPath); err != nil {
		showError(a.mw, "Ouverture du journal", err)
	}
}

func (a *App) showAbout() {
	runAboutDialog(a.mw, a.deps, a.icon)
}

func (a *App) dialogDeps() dialogDeps {
	return dialogDeps{
		store:  a.deps.Store,
		engine: a.deps.Engine,
		runner: a.deps.Runner,
		prober: a.deps.Prober,
		log:    a.deps.Log,
		icon:   a.icon,
	}
}

// dialogDeps est le sous-ensemble de dependances necessaire aux fenetres.
type dialogDeps struct {
	store  *config.Store
	engine *engine.Engine
	runner *executor.Runner
	prober proc.Prober
	log    *slog.Logger
	icon   *walk.Icon
}
