//go:build windows

package webui

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	hostClassName   = "ProcWatchWebHost"
	flyoutClassName = "ProcWatchWebFlyout"

	csDropShadow       = 0x00020000
	dwmwaCornerPref    = 33 // DWMWA_WINDOW_CORNER_PREFERENCE (Windows 11)
	dwmwcpRound        = 2  // DWMWCP_ROUND
	flyoutMarginLogPix = 12
)

// wmDeferred execute les actions reportees d'une fenetre : une action
// declenchee depuis un rappel WebView2 (fermer la fenetre, ouvrir le
// navigateur) ne doit pas s'executer a l'interieur de ce rappel.
const wmDeferred = win.WM_APP + 0x50

// Couleur de fond, identique a celle des pages : evite un eclair blanc avant
// le premier affichage.
const backgroundR, backgroundG, backgroundB = 0xf3, 0xf4, 0xf6

var (
	classOnce sync.Once
	classErr  error
	// Fenetres hotes par handle. Lu et ecrit uniquement sur le fil de
	// l'interface.
	hosts = map[win.HWND]*Window{}
)

type windowState int

const (
	stateWaitingEnv windowState = iota
	stateCreating
	stateActive
	stateClosed
)

// Window est une fenetre web ouverte.
type Window struct {
	m    *Manager
	spec WindowSpec
	hwnd win.HWND

	handlers   *windowHandlers
	controller com
	webview    com
	state      windowState

	openedAt   time.Time
	pageLoaded bool
	readyAfter time.Duration
	deferred   []func()

	// modified : la page a signale des modifications non enregistrees.
	// closing : fermeture demandee par le programme, sans confirmation.
	modified bool
	closing  bool
	// closeOnDeactivate : fermer quand la fenetre perd le focus.
	closeOnDeactivate bool
}

// registerHostClass inscrit les classes des fenetres hotes (normale et
// volante, cette derniere avec une ombre). Le tremplin de la procedure de
// fenetre est cree une seule fois pour toute la vie du processus :
// windows.NewCallback n'est jamais libere.
func registerHostClass() error {
	classOnce.Do(func() {
		brush, _, _ := procCreateSolidBrush.Call(uintptr(backgroundR) | uintptr(backgroundG)<<8 | uintptr(backgroundB)<<16)
		proc := windows.NewCallback(hostWndProc)
		for _, c := range []struct {
			name  string
			style uint32
		}{
			{hostClassName, win.CS_HREDRAW | win.CS_VREDRAW},
			{flyoutClassName, win.CS_HREDRAW | win.CS_VREDRAW | csDropShadow},
		} {
			name, _ := syscall.UTF16PtrFromString(c.name)
			wc := win.WNDCLASSEX{
				Style:         c.style,
				LpfnWndProc:   proc,
				HInstance:     win.GetModuleHandle(nil),
				HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
				HbrBackground: win.HBRUSH(brush),
				LpszClassName: name,
			}
			wc.CbSize = uint32(unsafe.Sizeof(wc))
			if win.RegisterClassEx(&wc) == 0 {
				classErr = fmt.Errorf("inscription de la classe de fenetre : %w", windows.GetLastError())
				return
			}
		}
	})
	return classErr
}

func hostWndProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) (result uintptr) {
	defer recoverCallback("procedure de fenetre")
	if w := hosts[hwnd]; w != nil {
		if r, handled := w.handle(msg, wParam, lParam); handled {
			return r
		}
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}

func newWindow(m *Manager, spec WindowSpec) (*Window, error) {
	if err := registerHostClass(); err != nil {
		return nil, err
	}
	class, style, exStyle := hostClassName, uint32(win.WS_OVERLAPPEDWINDOW), uint32(0)
	if spec.Flyout {
		class, style = flyoutClassName, win.WS_POPUP|win.WS_CLIPCHILDREN
		exStyle = win.WS_EX_TOOLWINDOW | win.WS_EX_TOPMOST
	}
	className, _ := syscall.UTF16PtrFromString(class)
	title, _ := syscall.UTF16PtrFromString(spec.Title)

	hwnd := win.CreateWindowEx(exStyle, className, title, style,
		win.CW_USEDEFAULT, win.CW_USEDEFAULT, 800, 600,
		0, 0, win.GetModuleHandle(nil), nil)
	if hwnd == 0 {
		return nil, fmt.Errorf("creation de la fenetre : %w", windows.GetLastError())
	}

	w := &Window{m: m, spec: spec, hwnd: hwnd, openedAt: time.Now(), closeOnDeactivate: spec.CloseOnDeactivate}
	hosts[hwnd] = w

	if spec.Flyout {
		// Coins arrondis de Windows 11 ; sans effet (et sans erreur
		// genante) sur Windows 10.
		pref := int32(dwmwcpRound)
		_, _, _ = procDwmSetWindowAttribute.Call(uintptr(hwnd), dwmwaCornerPref, uintptr(unsafe.Pointer(&pref)), 4)
	}

	large, small := m.iconsAt(spec.Icon)
	if large != 0 {
		win.SendMessage(hwnd, win.WM_SETICON, 1, uintptr(large)) // ICON_BIG
	}
	if small != 0 {
		win.SendMessage(hwnd, win.WM_SETICON, 0, uintptr(small)) // ICON_SMALL
	}

	show := int32(win.SW_SHOWNORMAL)
	switch {
	case spec.Flyout:
		w.placeFlyout()
	case spec.Placement != nil && w.applyPlacement(*spec.Placement):
		if spec.Placement.Maximized {
			show = win.SW_SHOWMAXIMIZED
		}
	default:
		w.placeOnCursorMonitor()
	}
	if spec.NoActivate {
		win.ShowWindow(hwnd, win.SW_SHOWNOACTIVATE)
	} else {
		win.ShowWindow(hwnd, show)
		win.SetForegroundWindow(hwnd)
	}
	return w, nil
}

// cascadeStepLogPix : decalage d'une fenetre rouverte a la place d'une autre.
const cascadeStepLogPix = 30

// applyPlacement place la fenetre, avant son affichage, selon un placement
// retenu ; faux s'il n'est plus visible sur aucun ecran.
func (w *Window) applyPlacement(p Placement) bool {
	r := win.RECT{Left: p.Left, Top: p.Top, Right: p.Right, Bottom: p.Bottom}
	hmon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), win.MONITOR_DEFAULTTONULL)
	if hmon == 0 {
		return false
	}
	mi := win.MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if !win.GetMonitorInfo(win.HMONITOR(hmon), &mi) {
		return false
	}
	work := Rect{mi.RcWork.Left, mi.RcWork.Top, mi.RcWork.Right, mi.RcWork.Bottom}
	p, ok := Fit(p, work)
	if !ok {
		return false
	}
	var open []Rect
	for _, o := range w.m.windows {
		var or win.RECT
		if o != w && !o.spec.Flyout && o.state != stateClosed && win.GetWindowRect(o.hwnd, &or) {
			open = append(open, Rect{or.Left, or.Top, or.Right, or.Bottom})
		}
	}
	p = Cascade(p, open, scale(cascadeStepLogPix, w.dpi()), work)
	// Deux fois : le premier deplacement peut changer d'ecran, donc
	// d'echelle, et Windows redimensionne alors la fenetre (WM_DPICHANGED).
	for range 2 {
		win.SetWindowPos(w.hwnd, 0, p.Left, p.Top, p.Right-p.Left, p.Bottom-p.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
	}
	return true
}

// savePlacement transmet la position et la taille de la fenetre normale
// (hors agrandissement) et son etat agrandi. Jamais l'etat reduit : une
// fenetre reduite garde la position d'ou elle a ete reduite.
func (w *Window) savePlacement() {
	if w.spec.OnPlacement == nil || w.spec.Flyout {
		return
	}
	wp := win.WINDOWPLACEMENT{}
	wp.Length = uint32(unsafe.Sizeof(wp))
	if !win.GetWindowPlacement(w.hwnd, &wp) {
		return
	}
	// GetWindowPlacement rend des coordonnees de l'espace de travail, dont
	// l'origine est le coin de la zone de travail de l'ecran principal (une
	// barre des taches en haut ou a gauche la decale) : ramenees a l'ecran.
	dx, dy := workspaceOrigin()
	r := wp.RcNormalPosition
	maximized := wp.ShowCmd == win.SW_SHOWMAXIMIZED ||
		(wp.ShowCmd == win.SW_SHOWMINIMIZED && wp.Flags&win.WPF_RESTORETOMAXIMIZED != 0)
	w.spec.OnPlacement(Placement{
		Left: r.Left + dx, Top: r.Top + dy, Right: r.Right + dx, Bottom: r.Bottom + dy,
		Maximized: maximized,
	})
}

// workspaceOrigin rend le coin de la zone de travail de l'ecran principal,
// en pixels de l'ecran.
func workspaceOrigin() (int32, int32) {
	probe := win.RECT{Right: 1, Bottom: 1}
	hmon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&probe)), win.MONITOR_DEFAULTTOPRIMARY)
	mi := win.MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if !win.GetMonitorInfo(win.HMONITOR(hmon), &mi) {
		return 0, 0
	}
	return mi.RcWork.Left - mi.RcMonitor.Left, mi.RcWork.Top - mi.RcMonitor.Top
}

// cursorMonitor rend la position du pointeur et l'ecran ou il se trouve :
// celui ou l'utilisateur vient de cliquer.
func cursorMonitor() (win.POINT, win.MONITORINFO, bool) {
	var pt win.POINT
	win.GetCursorPos(&pt)
	probe := win.RECT{Left: pt.X, Top: pt.Y, Right: pt.X + 1, Bottom: pt.Y + 1}
	hmon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&probe)), win.MONITOR_DEFAULTTONEAREST)

	mi := win.MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	ok := win.GetMonitorInfo(win.HMONITOR(hmon), &mi)
	return pt, mi, ok
}

func clamp32(v, lo, hi int32) int32 { return max(lo, min(v, hi)) }

// placeFlyout place une fenetre volante contre la barre des taches, au plus
// pres du pointeur (donc de l'icone cliquee), quel que soit le bord ou se
// trouve la barre.
func (w *Window) placeFlyout() {
	pt, mi, ok := cursorMonitor()
	if !ok {
		return
	}
	work, mon := mi.RcWork, mi.RcMonitor
	dpi := w.dpi()
	margin := scale(flyoutMarginLogPix, dpi)
	width := min(scale(w.spec.Width, dpi), work.Right-work.Left-2*margin)
	height := min(scale(w.spec.Height, dpi), work.Bottom-work.Top-2*margin)

	// Barre en bas (cas courant, et repli si elle est masquee).
	x := clamp32(pt.X-width/2, work.Left+margin, work.Right-width-margin)
	y := work.Bottom - height - margin
	switch {
	case work.Top > mon.Top: // barre en haut
		y = work.Top + margin
	case work.Left > mon.Left: // barre a gauche
		x = work.Left + margin
		y = clamp32(pt.Y-height/2, work.Top+margin, work.Bottom-height-margin)
	case work.Right < mon.Right: // barre a droite
		x = work.Right - width - margin
		y = clamp32(pt.Y-height/2, work.Top+margin, work.Bottom-height-margin)
	}
	win.SetWindowPos(w.hwnd, win.HWND_TOPMOST, x, y, width, height, win.SWP_NOACTIVATE)
}

// placeOnCursorMonitor dimensionne la fenetre a l'echelle de l'ecran et la
// centre dans la zone de travail de l'ecran ou se trouve le pointeur : celui
// ou l'utilisateur vient de cliquer.
func (w *Window) placeOnCursorMonitor() {
	_, mi, ok := cursorMonitor()
	if !ok {
		return
	}
	work := mi.RcWork

	dpi := w.dpi()
	width := min(scale(w.spec.Width, dpi), work.Right-work.Left)
	height := min(scale(w.spec.Height, dpi), work.Bottom-work.Top)
	x := work.Left + (work.Right-work.Left-width)/2
	y := work.Top + (work.Bottom-work.Top-height)/2
	win.SetWindowPos(w.hwnd, 0, x, y, width, height, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
}

func (w *Window) dpi() int {
	if d := int(win.GetDpiForWindow(w.hwnd)); d > 0 {
		return d
	}
	return 96
}

func scale(v, dpi int) int32 { return int32(v * dpi / 96) }

// lparamPtr lit un pointeur transmis dans lParam. La conversion passe par
// l'adresse de la variable : go vet refuse uintptr -> unsafe.Pointer direct.
func lparamPtr[T any](l uintptr) *T { return *(**T)(unsafe.Pointer(&l)) }

func (w *Window) handle(msg uint32, wParam, lParam uintptr) (uintptr, bool) {
	switch msg {
	case win.WM_SIZE:
		w.fitController()
		return 0, true

	case win.WM_MOVE:
		if w.controller.valid() {
			_ = w.controller.call(ctlNotifyParentWindowPositionChanged)
		}

	case win.WM_DPICHANGED:
		r := lparamPtr[win.RECT](lParam)
		win.SetWindowPos(w.hwnd, 0, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top,
			win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		return 0, true

	case win.WM_GETMINMAXINFO:
		if w.spec.MinWidth > 0 && w.spec.MinHeight > 0 {
			mmi := lparamPtr[win.MINMAXINFO](lParam)
			dpi := w.dpi()
			mmi.PtMinTrackSize = win.POINT{X: scale(w.spec.MinWidth, dpi), Y: scale(w.spec.MinHeight, dpi)}
			return 0, true
		}

	case win.WM_ACTIVATE:
		result := win.DefWindowProc(w.hwnd, msg, wParam, lParam)
		if wParam&0xffff != win.WA_INACTIVE {
			w.focusContent()
		} else if w.closeOnDeactivate {
			w.Close()
		}
		return result, true

	case wmDeferred:
		pending := w.deferred
		w.deferred = nil
		for _, fn := range pending {
			fn()
		}
		return 0, true

	case win.WM_CLOSE:
		if !w.closing && w.modified && w.spec.UnsavedPrompt != "" && !w.Confirm(w.spec.Title, w.spec.UnsavedPrompt) {
			return 0, true
		}
		win.DestroyWindow(w.hwnd)
		return 0, true

	case win.WM_DESTROY:
		w.teardown()
		return 0, true
	}
	return 0, false
}

// later reporte une action apres le rappel en cours.
func (w *Window) later(fn func()) {
	w.deferred = append(w.deferred, fn)
	win.PostMessage(w.hwnd, wmDeferred, 0, 0)
}

func (w *Window) fitController() {
	if !w.controller.valid() {
		return
	}
	var rc win.RECT
	if win.GetClientRect(w.hwnd, &rc) {
		if err := putBounds(w.controller, rc); err != nil {
			w.m.log.Debug("dimensionnement de la vue web", "erreur", err)
		}
	}
}

func (w *Window) focusContent() {
	if w.controller.valid() {
		_ = w.controller.call(ctlMoveFocus, moveFocusProgrammatic)
	}
}

// ---------------------------------------------------------------------------
// Creation du controleur
// ---------------------------------------------------------------------------

func (w *Window) createController(env com) {
	w.state = stateCreating
	w.handlers = newWindowHandlers(w)
	if err := createController(env, w.hwnd, w.handlers.controllerCompleted); err != nil {
		w.fail(fmt.Errorf("creation du controleur WebView2 : %w", err))
	}
}

// createController cree la vue en mode InPrivate : aucun profil, donc aucun
// compte associe, et rien de persistant dans le dossier de donnees. Les
// pages de ProcWatch ne gardent rien cote navigateur. Un runtime trop ancien
// pour les options de controleur recoit une creation classique.
func createController(env com, hwnd win.HWND, handler uintptr) error {
	env10 := env.query(iidEnvironment10)
	if !env10.valid() {
		return env.call(envCreateController, uintptr(hwnd), handler)
	}
	defer env10.release()

	opts, err := env10.getObject(env10CreateControllerOptions)
	if err != nil {
		return env.call(envCreateController, uintptr(hwnd), handler)
	}
	defer opts.release()
	if err := opts.call(ctlOptPutIsInPrivateModeEnabled, boolArg(true)); err != nil {
		return err
	}
	return env10.call(env10CreateControllerWithOption, uintptr(hwnd), opts.this(), handler)
}

func (w *Window) controllerCompleted(code uintptr, c com) {
	if w.state == stateClosed {
		// Fenetre fermee pendant la creation : le controleur, emprunte, est
		// ferme sans etre conserve.
		if c.valid() {
			_ = c.call(ctlClose)
		}
		return
	}
	if err := hresult(code); err != nil || !c.valid() {
		if err == nil {
			err = fmt.Errorf("controleur absent")
		}
		w.fail(fmt.Errorf("creation du controleur WebView2 : %w", err))
		return
	}

	c.addRef()
	w.controller = c

	wv, err := c.getObject(ctlGetCoreWebView2)
	if err != nil {
		w.fail(fmt.Errorf("acces a la vue WebView2 : %w", err))
		return
	}
	w.webview = wv
	w.configure()

	h := w.handlers
	steps := []struct {
		idx     int
		handler uintptr
	}{
		{wvAddNavigationStarting, h.navigationStarting},
		{wvAddNavigationCompleted, h.navigationCompleted},
		{wvAddNewWindowRequested, h.newWindowRequested},
		{wvAddWebResourceRequested, h.resourceRequested},
		{wvAddWebMessageReceived, h.messageReceived},
		{wvAddProcessFailed, h.processFailed},
	}
	for _, s := range steps {
		if err := wv.addHandler(s.idx, s.handler); err != nil {
			w.fail(fmt.Errorf("abonnement aux evenements WebView2 : %w", err))
			return
		}
	}
	if err := wv.callString(wvAddWebResourceRequestedFilter, Origin+"/*", resourceContextAll); err != nil {
		w.fail(fmt.Errorf("interception des ressources : %w", err))
		return
	}

	w.state = stateActive
	w.fitController()
	if err := wv.callString(wvNavigate, Origin+"/"+w.spec.Page); err != nil {
		w.fail(fmt.Errorf("chargement de la page : %w", err))
		return
	}
	if win.GetForegroundWindow() == w.hwnd {
		w.focusContent()
	}
}

// configure applique les reglages de confinement : ni outils de developpement,
// ni menus, ni raccourcis du navigateur (F5, Ctrl+P...), ni remplissage
// automatique, sauf en mode diagnostic.
func (w *Window) configure() {
	debugMode := w.m.opts.Debug

	if s, err := w.webview.getObject(wvGetSettings); err == nil {
		_ = s.call(setPutAreDevToolsEnabled, boolArg(debugMode))
		_ = s.call(setPutAreDefaultContextMenusEnabled, boolArg(debugMode))
		_ = s.call(setPutIsZoomControlEnabled, boolArg(false))
		_ = s.call(setPutIsStatusBarEnabled, boolArg(false))
		_ = s.call(setPutAreDefaultScriptDialogsEnabled, boolArg(false))

		if s3 := s.query(iidSettings3); s3.valid() {
			_ = s3.call(set3PutAreBrowserAcceleratorKeysEnabled, boolArg(debugMode))
			s3.release()
		}
		if s4 := s.query(iidSettings4); s4.valid() {
			_ = s4.call(set4PutIsGeneralAutofillEnabled, boolArg(false))
			_ = s4.call(set4PutIsPasswordAutosaveEnabled, boolArg(false))
			s4.release()
		}
		// SmartScreen : verification de reputation des pages, qui interroge
		// Microsoft. Les pages sont celles de l'executable.
		if s8 := s.query(iidSettings8); s8.valid() {
			_ = s8.call(set8PutIsReputationCheckingRequired, boolArg(false))
			s8.release()
		}
		s.release()
	}

	if c2 := w.controller.query(iidController2); c2.valid() {
		_ = c2.call(ctl2PutDefaultBackgroundColor, colorArg(255, backgroundR, backgroundG, backgroundB))
		c2.release()
	}
}

// ---------------------------------------------------------------------------
// Evenements de la vue (arguments empruntes, valables le temps du rappel)
// ---------------------------------------------------------------------------

func (w *Window) navigationStarting(args com) {
	uri, _ := args.getString(navStartGetURI)
	if IsInternalURL(uri) {
		return
	}
	_ = args.call(navStartPutCancel, boolArg(true))
	userInitiated, _ := args.getInt32(navStartGetIsUserInitiated)
	w.openExternal(uri, userInitiated != 0)
}

func (w *Window) newWindowRequested(args com) {
	_ = args.call(newWinPutHandled, boolArg(true))
	uri, _ := args.getString(newWinGetURI)
	userInitiated, _ := args.getInt32(newWinGetIsUserInitiated)
	w.openExternal(uri, userInitiated != 0)
}

// openExternal confie au navigateur une adresse web dont l'ouverture vient
// d'un geste de l'utilisateur. Toute autre navigation est simplement annulee.
func (w *Window) openExternal(uri string, userInitiated bool) {
	if !userInitiated || !IsExternalWebURL(uri) || w.m.opts.OpenExternal == nil {
		w.m.log.Debug("navigation refusee", "adresse", uri)
		return
	}
	w.later(func() {
		if err := w.m.opts.OpenExternal(uri); err != nil {
			w.m.log.Warn("ouverture dans le navigateur", "erreur", err)
		}
	})
}

func (w *Window) resourceRequested(args com) {
	env := w.m.env
	if !env.valid() {
		return
	}
	req, err := args.getObject(resReqGetRequest)
	if err != nil {
		return
	}
	defer req.release()

	uri, _ := req.getString(requestGetURI)
	status, reason := 200, "OK"
	name, ok := AssetPath(uri)
	var body []byte
	switch {
	case ok && strings.HasPrefix(name, LocalPrefix):
		// Ressource propre a la fenetre (image d'un document) : servie
		// seulement si la fenetre la reconnait.
		ok = false
		if w.spec.Resource != nil {
			body, ok = w.spec.Resource(strings.TrimPrefix(name, LocalPrefix))
		}
	case ok:
		if body, err = fs.ReadFile(w.m.assets, name); err != nil {
			ok = false
		}
	}
	if !ok {
		status, reason, body, name = 404, "Not Found", nil, "introuvable.txt"
	}

	stream, err := newMemStream(body)
	if err != nil {
		w.m.log.Warn("ressource web", "erreur", err)
		return
	}
	defer stream.release()

	reasonP, _ := windows.UTF16PtrFromString(reason)
	headersP, _ := windows.UTF16PtrFromString(ResponseHeaders(name))
	var resp unsafe.Pointer
	r, _, _ := syscall.SyscallN(env.fn(envCreateWebResourceResponse), env.this(),
		stream.this(), uintptr(status),
		uintptr(unsafe.Pointer(reasonP)), uintptr(unsafe.Pointer(headersP)),
		uintptr(unsafe.Pointer(&resp)))
	if err := hresult(r); err != nil || resp == nil {
		w.m.log.Warn("ressource web", "adresse", uri, "erreur", err)
		return
	}
	response := com{resp}
	defer response.release()
	_ = args.call(resReqPutResponse, response.this())
}

func (w *Window) messageReceived(args com) {
	if source, _ := args.getString(msgGetSource); !IsInternalURL(source) {
		w.m.log.Warn("message d'une origine inattendue ignore", "origine", source)
		return
	}
	raw, err := args.getString(msgGetWebMessageAsJSON)
	if err != nil {
		return
	}
	req, err := ParseRequest(raw)
	if err != nil {
		w.m.log.Debug("message de page ignore", "erreur", err)
		return
	}

	if req.Method == MethodClose {
		out, _ := EncodeResponse(req.ID, nil, nil)
		w.post(out)
		w.Close()
		return
	}
	if req.Method == MethodModified {
		var modified bool
		herr := json.Unmarshal(req.Data, &modified)
		if herr == nil && modified != w.modified {
			w.modified = modified
			w.showModified()
		}
		out, _ := EncodeResponse(req.ID, nil, herr)
		w.post(out)
		return
	}

	data, herr := w.call(req)
	out, _ := EncodeResponse(req.ID, data, herr)
	w.post(out)
}

// showModified signale dans la barre de titre des modifications non
// enregistrees : « ● README.md — Markdown ».
func (w *Window) showModified() {
	title := w.spec.Title
	if w.modified {
		title = "● " + title
	}
	if p, err := syscall.UTF16PtrFromString(title); err == nil {
		procSetWindowTextW.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(p)))
	}
}

// call execute le gestionnaire en le protegeant : une panique dans une page
// ne doit pas emporter l'application, et donc la surveillance.
func (w *Window) call(req Request) (data any, err error) {
	if w.spec.Handler == nil {
		return nil, fmt.Errorf("%w : %s", ErrUnknownMethod, req.Method)
	}
	defer func() {
		if r := recover(); r != nil {
			w.m.log.Error("panique dans un gestionnaire de page",
				"methode", req.Method, "panique", r, "pile", string(debug.Stack()))
			data, err = nil, fmt.Errorf("erreur interne (%s)", req.Method)
		}
	}()
	return w.spec.Handler(w, req.Method, req.Data)
}

func (w *Window) navigationCompleted(args com) {
	if ok, _ := args.getInt32(navDoneGetIsSuccess); ok == 0 {
		status, _ := args.getInt32(navDoneGetWebErrorStatus)
		w.m.log.Warn("chargement de page en echec", "page", w.spec.Page, "statut", status)
	}
	if w.pageLoaded {
		return
	}
	w.pageLoaded = true
	w.readyAfter = time.Since(w.openedAt)
	w.m.log.Debug("fenetre web prete", "page", w.spec.Page, "ms", w.readyAfter.Milliseconds())
	if w.spec.OnReady != nil {
		w.spec.OnReady(w)
	}
}

func (w *Window) processFailed(args com) {
	kind, _ := args.getInt32(procFailedGetKind)
	switch kind {
	case processFailedBrowserExited:
		w.later(w.m.browserExited)
	case processFailedRenderExited, processFailedRenderUnresponsive:
		w.m.log.Warn("processus d'affichage WebView2 en echec : rechargement", "page", w.spec.Page, "type", kind)
		w.later(func() {
			if w.webview.valid() {
				_ = w.webview.callString(wvNavigate, Origin+"/"+w.spec.Page)
			}
		})
	default:
		w.m.log.Debug("processus annexe WebView2 en echec", "type", kind)
	}
}

// ---------------------------------------------------------------------------
// Interface publique de la fenetre
// ---------------------------------------------------------------------------

// Key rend la cle de la fenetre.
func (w *Window) Key() string { return w.spec.Key }

// ReadyAfter rend le temps ecoule entre la demande d'ouverture et la fin du
// premier chargement de la page (zero tant qu'elle n'est pas chargee).
func (w *Window) ReadyAfter() time.Duration { return w.readyAfter }

// Emit pousse un evenement vers la page.
func (w *Window) Emit(name string, data any) error {
	if w.state != stateActive || !w.webview.valid() {
		return fmt.Errorf("fenetre %q inactive", w.spec.Key)
	}
	s, err := EncodeEvent(name, data)
	if err != nil {
		return err
	}
	w.post(s)
	return nil
}

func (w *Window) post(json string) {
	if !w.webview.valid() {
		return
	}
	if err := w.webview.callString(wvPostWebMessageAsJSON, json); err != nil {
		w.m.log.Debug("message vers la page non remis", "erreur", err)
	}
}

// Close ferme la fenetre, sans confirmation. La fermeture est differee :
// appelable depuis un gestionnaire de page.
func (w *Window) Close() {
	if w.state != stateClosed {
		w.closing = true
		win.PostMessage(w.hwnd, win.WM_CLOSE, 0, 0)
	}
}

// SetCloseOnDeactivate choisit si la fenetre se ferme en perdant le focus
// (epingle d'une fenetre volante).
func (w *Window) SetCloseOnDeactivate(on bool) { w.closeOnDeactivate = on }

// Handle rend le handle Win32 de la fenetre, pour servir de proprietaire a
// une boite de dialogue.
func (w *Window) Handle() win.HWND { return w.hwnd }

// Confirm pose une question oui/non dans une boite modale de la fenetre.
// "Non" est le bouton par defaut.
func (w *Window) Confirm(title, question string) bool {
	t, _ := syscall.UTF16PtrFromString(title)
	q, _ := syscall.UTF16PtrFromString(question)
	return win.MessageBox(w.hwnd, q, t, win.MB_YESNO|win.MB_ICONWARNING|win.MB_DEFBUTTON2) == win.IDYES
}

// Focus ramene la fenetre au premier plan.
func (w *Window) Focus() {
	if win.IsIconic(w.hwnd) {
		win.ShowWindow(w.hwnd, win.SW_RESTORE)
	}
	win.SetForegroundWindow(w.hwnd)
}

func (w *Window) destroyNow() {
	if w.state != stateClosed {
		win.DestroyWindow(w.hwnd)
	}
}

func (w *Window) fail(err error) {
	w.m.report(err)
	w.Close()
}

// teardown libere le controleur et la vue a la destruction de la fenetre.
func (w *Window) teardown() {
	if w.state == stateClosed {
		return
	}
	// Pendant WM_DESTROY, la fenetre existe encore : derniere occasion de
	// relever sa position (fermeture par l'utilisateur ou sortie du
	// programme, qui detruit toutes les fenetres).
	w.savePlacement()
	w.state = stateClosed

	if w.controller.valid() {
		_ = w.controller.call(ctlClose)
	}
	w.webview.release()
	w.controller.release()
	w.webview, w.controller = com{}, com{}
	if w.handlers != nil {
		w.handlers.release()
	}

	delete(hosts, w.hwnd)
	w.m.windowClosed(w)
	if w.spec.OnClosed != nil {
		w.spec.OnClosed()
	}
}
