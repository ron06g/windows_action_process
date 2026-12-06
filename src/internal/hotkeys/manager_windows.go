//go:build windows

package hotkeys

import (
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"procwatch/internal/config"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmHotkey   = 0x0312
	wmCommands = 0x8000 + 1 // WM_APP + 1 : file de commandes a traiter

	modNoRepeat = 0x4000
	// hwndMessage vaut (HWND)-3 : fenetre sans affichage, qui ne recoit que
	// les messages qu'on lui adresse.
	hwndMessage = ^uintptr(2)
	// testID est reserve a l'essai d'une combinaison ; les raccourcis
	// utilisent 1..N.
	testID = 0xBFFF

	errHotkeyAlreadyRegistered = syscall.Errno(1409)

	className = "ProcWatchHotkeys"
)

// ErrTaken signale une combinaison que Windows refuse : prise par une autre
// application, ou reservee par le systeme (Win+L...).
var ErrTaken = errors.New("combinaison déjà utilisée par une autre application ou réservée par Windows")

// ErrReplacesShell est un avertissement : la combinaison est disponible, mais
// elle remplace un raccourci de la barre des taches de Windows (Win+1...).
var ErrReplacesShell = errors.New("remplace un raccourci de la barre des tâches de Windows")

type winMsg struct {
	hwnd    uintptr
	message uint32
	_       uint32
	wparam  uintptr
	lparam  uintptr
	time    uint32
	pt      [2]int32
}

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type binding struct {
	hotkey config.Hotkey
	combo  Combo
}

// Manager enregistre les raccourcis aupres de Windows et signale leur
// declenchement.
//
// Les raccourcis appartiennent a un fil systeme dedie, qui pompe ses
// messages : independant de walk, il ne se fige pas pendant une boite de
// dialogue modale. Ce fil n'est cree qu'au premier raccourci actif (ou au
// premier essai de combinaison) ; sans raccourci, rien ne tourne.
//
// Toutes les methodes sont utilisables depuis n'importe quelle goroutine.
type Manager struct {
	log     *slog.Logger
	fire    func(config.Hotkey)
	report  func(map[string]Status)
	capture func(CapturedKey)

	mu        sync.Mutex
	cfg       config.HotkeysConfig
	suspended bool
	hwnd      uintptr
	queue     []func()
	done      chan struct{}
	closed    bool

	// Etat du fil des raccourcis, lu et ecrit par lui seul : raccourcis
	// actifs par identifiant ; pour le crochet, raccourcis par touche et
	// touches avalees encore enfoncees.
	registered map[int]binding
	hook       uintptr
	hookKeys   map[uint16][]int
	hookHeld   map[uint16]bool
	// Saisie d'une combinaison dans les options : le crochet intercepte les
	// combinaisons Win+chiffre pour la page. ctrlHeld distingue un Ctrl
	// enfonce de celui que simule AltGr ; captured attend d'etre transmise.
	capturing bool
	ctrlHeld  map[uint16]bool
	captured  *CapturedKey
}

// NewManager prepare le gestionnaire. fire est appele depuis le fil des
// raccourcis a chaque declenchement : il ne doit pas bloquer. report recoit
// l'etat d'enregistrement de chaque raccourci actif apres chaque
// application de la configuration. capture recoit, pendant une suspension
// (saisie d'une combinaison), les combinaisons que l'Explorateur avalerait.
func NewManager(log *slog.Logger, fire func(config.Hotkey), report func(map[string]Status), capture func(CapturedKey)) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{log: log, fire: fire, report: report, capture: capture,
		registered: map[int]binding{}, hookKeys: map[uint16][]int{}, hookHeld: map[uint16]bool{},
		ctrlHeld: map[uint16]bool{}}
}

// wanted indique si une configuration a au moins un raccourci a enregistrer.
func wanted(cfg config.HotkeysConfig) bool {
	if !cfg.Enabled {
		return false
	}
	for _, h := range cfg.Items {
		if h.Enabled {
			return true
		}
	}
	return false
}

// Apply enregistre les raccourcis de la configuration, en remplacement des
// precedents. L'enregistrement est asynchrone ; son resultat arrive par
// report.
func (m *Manager) Apply(cfg config.HotkeysConfig) {
	cfg.Items = append([]config.Hotkey(nil), cfg.Items...)
	m.mu.Lock()
	unchanged := m.hwnd != 0 && reflect.DeepEqual(m.cfg, cfg)
	m.cfg = cfg
	running := m.hwnd != 0
	m.mu.Unlock()

	// Une autre partie de la configuration a change : les raccourcis restent
	// en place.
	if unchanged {
		return
	}

	if !running && !wanted(cfg) {
		// Rien a enregistrer : le fil n'est pas cree pour autant.
		if m.report != nil {
			m.report(map[string]Status{})
		}
		return
	}
	m.post(m.sync)
}

// Suspend retire temporairement tous les raccourcis (on) ou les retablit.
// Pendant la saisie d'une combinaison dans les options, un raccourci existant
// doit parvenir a la page au lieu de se declencher.
func (m *Manager) Suspend(on bool) {
	m.mu.Lock()
	changed := m.suspended != on
	m.suspended = on
	running := m.hwnd != 0
	m.mu.Unlock()
	if changed && running {
		m.post(m.sync)
	}
}

// Test essaie d'enregistrer une combinaison, puis la libere aussitot : nil
// signifie qu'elle est libre. Les raccourcis de ProcWatch eux-memes ne sont
// pas detectes s'ils sont suspendus (voir Suspend).
func (m *Manager) Test(c Combo) error {
	if err := c.Check(); err != nil {
		return err
	}
	reply := make(chan error, 1)
	if !m.post(func() {
		err := m.register(testID, c)
		if err == nil {
			m.unregister(testID)
		}
		// Combinaison interceptee par l'Explorateur : ProcWatch la prend en
		// charge par son crochet, quitte a remplacer le raccourci de Windows.
		if c.ShellReserved() && err != nil {
			err = ErrReplacesShell
		}
		reply <- err
	}) {
		return errors.New("gestion des raccourcis indisponible")
	}
	select {
	case err := <-reply:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("gestion des raccourcis sans réponse")
	}
}

// Close retire tous les raccourcis et arrete le fil.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	hwnd, done := m.hwnd, m.done
	if hwnd != 0 {
		m.queue = append(m.queue, m.quit)
		procPostMessageW.Call(hwnd, wmCommands, 0, 0)
	}
	m.mu.Unlock()
	if hwnd != 0 {
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
}

// window rend la fenetre de messages du fil des raccourcis (0 s'il n'est pas
// demarre). Elle sert aussi de proprietaire du presse-papier.
func (m *Manager) window() uintptr {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hwnd
}

// post confie une fonction au fil des raccourcis, en le demarrant au besoin.
func (m *Manager) post(fn func()) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return false
	}
	if m.hwnd == 0 {
		if err := m.startLocked(); err != nil {
			m.log.Error("raccourcis clavier indisponibles", "erreur", err)
			return false
		}
	}
	m.queue = append(m.queue, fn)
	if r, _, err := procPostMessageW.Call(m.hwnd, wmCommands, 0, 0); r == 0 {
		m.log.Error("raccourcis clavier : commande non transmise", "erreur", err)
		return false
	}
	return true
}

func (m *Manager) startLocked() error {
	ready := make(chan uintptr, 1)
	failed := make(chan error, 1)
	m.done = make(chan struct{})
	go m.loop(ready, failed)
	select {
	case hwnd := <-ready:
		m.hwnd = hwnd
		return nil
	case err := <-failed:
		return err
	}
}

var registerClass = sync.OnceValue(func() error {
	name, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return err
	}
	inst, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassEx{
		// Aucune procedure propre : les seuls messages utiles (WM_HOTKEY,
		// commandes) sont traites dans la boucle, le reste par le systeme.
		lpfnWndProc:   procDefWindowProcW.Addr(),
		hInstance:     inst,
		lpszClassName: name,
	}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx : %w", err)
	}
	return nil
})

// loop est le fil des raccourcis. Il n'est jamais rendu au sequenceur de Go :
// les raccourcis et la fenetre appartiennent au fil qui les a crees, et
// disparaissent avec lui.
func (m *Manager) loop(ready chan<- uintptr, failed chan<- error) {
	runtime.LockOSThread()
	defer close(m.done)

	if err := registerClass(); err != nil {
		failed <- err
		return
	}
	name, _ := windows.UTF16PtrFromString(className)
	inst, _, _ := procGetModuleHandleW.Call(0)
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(name)), 0, 0,
		0, 0, 0, 0, hwndMessage, 0, inst, 0)
	if hwnd == 0 {
		failed <- fmt.Errorf("creation de la fenetre des raccourcis : %w", err)
		return
	}
	ready <- hwnd

	var msg winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if r == 0 || r == ^uintptr(0) {
			return
		}
		switch {
		case msg.message == wmHotkey:
			m.onHotkey(int(msg.wparam))
		case msg.message == wmCommands && msg.hwnd == hwnd:
			m.drain()
		case msg.message == wmHookHotkey && msg.hwnd == hwnd:
			m.onHotkey(int(msg.wparam))
		case msg.message == wmHookCapture && msg.hwnd == hwnd:
			m.onCaptured()
		default:
			procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func (m *Manager) drain() {
	m.mu.Lock()
	queue := m.queue
	m.queue = nil
	m.mu.Unlock()
	for _, fn := range queue {
		fn()
	}
}

func (m *Manager) quit() {
	m.unregisterAll()
	procDestroyWindow.Call(m.hwnd)
	procPostQuitMessage.Call(0)
}

func (m *Manager) register(id int, c Combo) error {
	r, _, err := procRegisterHotKey.Call(m.hwnd, uintptr(id), uintptr(c.Mods|modNoRepeat), uintptr(c.VK))
	if r != 0 {
		return nil
	}
	if errors.Is(err, errHotkeyAlreadyRegistered) {
		return ErrTaken
	}
	return fmt.Errorf("combinaison refusée par Windows : %w", err)
}

func (m *Manager) unregister(id int) {
	procUnregisterHotKey.Call(m.hwnd, uintptr(id))
}

func (m *Manager) unregisterAll() {
	for id, b := range m.registered {
		if !b.combo.ShellReserved() {
			m.unregister(id)
		}
	}
	clear(m.registered)
	clear(m.hookKeys)
	_ = m.setHook(false)
}

// sync aligne les raccourcis enregistres sur la configuration courante.
func (m *Manager) sync() {
	m.mu.Lock()
	cfg, suspended := m.cfg, m.suspended
	m.mu.Unlock()

	m.unregisterAll()
	m.capturing = suspended && m.capture != nil
	if suspended {
		if m.capturing {
			if err := m.setHook(true); err != nil {
				m.log.Warn("saisie des combinaisons Win+chiffre impossible", "erreur", err)
			}
		}
		return
	}

	status := map[string]Status{}
	if cfg.Enabled {
		id := 0
		for _, h := range cfg.Items {
			if !h.Enabled {
				continue
			}
			c, err := ParseCombo(h.Keys)
			if err == nil {
				err = c.Check()
			}
			if err == nil {
				id++
				if c.ShellReserved() {
					m.hookKeys[c.VK] = append(m.hookKeys[c.VK], id)
					m.registered[id] = binding{hotkey: h, combo: c}
				} else if err = m.register(id, c); err == nil {
					m.registered[id] = binding{hotkey: h, combo: c}
				}
			}
			if err != nil {
				m.log.Warn("raccourci non enregistre", "raccourci", Name(h), "combinaison", h.Keys, "erreur", err)
				status[h.ID] = Status{Etat: "erreur", Texte: err.Error()}
				continue
			}
			status[h.ID] = Status{Etat: "ok"}
		}
	}
	if err := m.setHook(len(m.hookKeys) > 0); err != nil {
		m.log.Error("raccourcis Win+chiffre inactifs", "erreur", err)
		for id, b := range m.registered {
			if b.combo.ShellReserved() {
				status[b.hotkey.ID] = Status{Etat: "erreur", Texte: err.Error()}
				delete(m.registered, id)
			}
		}
		clear(m.hookKeys)
	}
	m.log.Debug("raccourcis enregistres", "nombre", len(m.registered), "crochet", m.hook != 0)
	if m.report != nil {
		m.report(status)
	}
}

func (m *Manager) onCaptured() {
	k := m.captured
	m.captured = nil
	if k == nil || !m.capturing {
		return
	}
	// Win encore enfonce : son relachement ouvrirait le menu Demarrer.
	maskModifiers()
	m.capture(*k)
}

func (m *Manager) onHotkey(id int) {
	b, ok := m.registered[id]
	if !ok {
		return
	}
	// Alt ou Win encore enfonce : leur relachement ouvrirait la barre de menus
	// de la fenetre active ou le menu Demarrer. Une touche neutre intercalee
	// l'empeche.
	if b.combo.Mods&(ModAlt|ModWin) != 0 {
		maskModifiers()
	}
	m.log.Info("raccourci declenche", "raccourci", Name(b.hotkey), "type", string(b.hotkey.Kind))
	if m.fire != nil {
		m.fire(b.hotkey)
	}
}
