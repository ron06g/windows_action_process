//go:build windows

package webui

import (
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

// Liaisons COM minimales vers WebView2.
//
// Seules les methodes utilisees sont appelees, par leur rang dans la table
// virtuelle de l'interface. Ces rangs ont ete releves dans l'en-tete officiel
// WebView2.h (SDK 1.0.2792.45) ; une interface COM publiee ne change plus,
// ses evolutions passent par de nouvelles interfaces (ICoreWebView2_2...).
// Les rangs 0 a 2 sont ceux d'IUnknown.
//
// La liaison generee de go-webview2 (pkg/webview2) n'est pas utilisable :
// son initialisation panique (rappel prenant une chaine, refuse par
// windows.NewCallback).
const (
	envCreateController             = 3
	envCreateWebResourceResponse    = 4
	env10CreateControllerOptions    = 20
	env10CreateControllerWithOption = 21

	ctlOptPutIsInPrivateModeEnabled = 6

	ctlPutBounds                         = 6
	ctlMoveFocus                         = 12
	ctlNotifyParentWindowPositionChanged = 23
	ctlClose                             = 24
	ctlGetCoreWebView2                   = 25
	ctl2PutDefaultBackgroundColor        = 27

	wvGetSettings                   = 3
	wvNavigate                      = 5
	wvAddNavigationStarting         = 7
	wvAddNavigationCompleted        = 15
	wvAddProcessFailed              = 25
	wvPostWebMessageAsJSON          = 32
	wvAddWebMessageReceived         = 34
	wvAddNewWindowRequested         = 44
	wvAddWebResourceRequested       = 55
	wvAddWebResourceRequestedFilter = 57

	setPutAreDefaultScriptDialogsEnabled    = 8
	setPutIsStatusBarEnabled                = 10
	setPutAreDevToolsEnabled                = 12
	setPutAreDefaultContextMenusEnabled     = 14
	setPutIsZoomControlEnabled              = 18
	set3PutAreBrowserAcceleratorKeysEnabled = 24
	set4PutIsPasswordAutosaveEnabled        = 26
	set4PutIsGeneralAutofillEnabled         = 28
	set8PutIsReputationCheckingRequired     = 36

	navStartGetURI             = 3
	navStartGetIsUserInitiated = 4
	navStartPutCancel          = 8

	navDoneGetIsSuccess      = 3
	navDoneGetWebErrorStatus = 4

	newWinGetURI             = 3
	newWinPutHandled         = 6
	newWinGetIsUserInitiated = 8

	msgGetSource           = 3
	msgGetWebMessageAsJSON = 4

	resReqGetRequest  = 3
	resReqPutResponse = 5
	requestGetURI     = 3

	procFailedGetKind = 3
)

// Valeurs d'enumerations WebView2 utilisees.
const (
	processFailedBrowserExited      = 0
	processFailedRenderExited       = 1
	processFailedRenderUnresponsive = 2
	moveFocusProgrammatic           = 0
	resourceContextAll              = 0
)

var (
	iidSettings3     = mustGUID("{fdb5ab74-af33-4854-84f0-0a631deb5eba}")
	iidSettings4     = mustGUID("{cb56846c-4168-4d53-b04f-03b6d6796ff2}")
	iidSettings8     = mustGUID("{9e6b0e8f-86ad-4e81-8147-a9b5edb68650}")
	iidController2   = mustGUID("{c979903e-d4ca-4228-92eb-47ee3fa96eab}")
	iidEnvironment10 = mustGUID("{ee0eb9df-6f12-46ce-b53f-3f47b9c928e0}")
)

var (
	modShlwapi                = windows.NewLazySystemDLL("shlwapi.dll")
	procSHCreateMemStream     = modShlwapi.NewProc("SHCreateMemStream")
	modGdi32                  = windows.NewLazySystemDLL("gdi32.dll")
	procCreateSolidBrush      = modGdi32.NewProc("CreateSolidBrush")
	modUser32                 = windows.NewLazySystemDLL("user32.dll")
	procMonitorFromRect       = modUser32.NewProc("MonitorFromRect")
	procSetWindowTextW        = modUser32.NewProc("SetWindowTextW")
	modShell32                = windows.NewLazySystemDLL("shell32.dll")
	procExtractIconExW        = modShell32.NewProc("ExtractIconExW")
	modDwmapi                 = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttribute = modDwmapi.NewProc("DwmSetWindowAttribute")
)

const ptrSize = unsafe.Sizeof(uintptr(0))

func mustGUID(s string) *windows.GUID {
	g, err := windows.GUIDFromString(s)
	if err != nil {
		panic(err)
	}
	return &g
}

// com designe un objet COM natif (memoire allouee par WebView2, jamais par
// Go). Tout objet COM commence par un pointeur vers sa table virtuelle.
type com struct{ p unsafe.Pointer }

// comFrom convertit un pointeur COM recu en argument d'un rappel. La
// conversion passe par l'adresse de la variable : go vet refuse
// uintptr -> unsafe.Pointer direct.
func comFrom(p uintptr) com { return com{*(*unsafe.Pointer)(unsafe.Pointer(&p))} }

func (c com) valid() bool   { return c.p != nil }
func (c com) this() uintptr { return uintptr(c.p) }

func (c com) fn(idx int) uintptr {
	vtbl := *(*unsafe.Pointer)(c.p)
	return *(*uintptr)(unsafe.Add(vtbl, uintptr(idx)*ptrSize))
}

// call invoque une methode ne prenant que des valeurs (aucun pointeur Go).
func (c com) call(idx int, args ...uintptr) error {
	r, _, _ := syscall.SyscallN(c.fn(idx), append([]uintptr{c.this()}, args...)...)
	return hresult(r)
}

func (c com) addRef() {
	if c.valid() {
		_, _, _ = syscall.SyscallN(c.fn(1), c.this())
	}
}

func (c com) release() {
	if c.valid() {
		_, _, _ = syscall.SyscallN(c.fn(2), c.this())
	}
}

// query rend l'interface demandee (a liberer), ou un objet invalide si
// l'objet ne la propose pas, par exemple avec un runtime trop ancien.
func (c com) query(iid *windows.GUID) com {
	if !c.valid() {
		return com{}
	}
	var out unsafe.Pointer
	r, _, _ := syscall.SyscallN(c.fn(0), c.this(), uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if r != 0 {
		return com{}
	}
	return com{out}
}

// getObject appelle un accesseur rendant une interface (a liberer).
func (c com) getObject(idx int) (com, error) {
	var out unsafe.Pointer
	r, _, _ := syscall.SyscallN(c.fn(idx), c.this(), uintptr(unsafe.Pointer(&out)))
	if err := hresult(r); err != nil {
		return com{}, err
	}
	if out == nil {
		return com{}, errors.New("objet COM absent")
	}
	return com{out}, nil
}

// getString appelle un accesseur rendant une chaine allouee par COM.
func (c com) getString(idx int) (string, error) {
	var s *uint16
	r, _, _ := syscall.SyscallN(c.fn(idx), c.this(), uintptr(unsafe.Pointer(&s)))
	if err := hresult(r); err != nil {
		return "", err
	}
	if s == nil {
		return "", nil
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(s))
	return windows.UTF16PtrToString(s), nil
}

// getInt32 appelle un accesseur rendant un BOOL ou une enumeration.
func (c com) getInt32(idx int) (int32, error) {
	var v int32
	r, _, _ := syscall.SyscallN(c.fn(idx), c.this(), uintptr(unsafe.Pointer(&v)))
	return v, hresult(r)
}

// callString appelle une methode prenant une chaine.
func (c com) callString(idx int, s string, extra ...uintptr) error {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return err
	}
	args := append([]uintptr{c.this(), uintptr(unsafe.Pointer(p))}, extra...)
	r, _, _ := syscall.SyscallN(c.fn(idx), args...)
	runtime.KeepAlive(p)
	return hresult(r)
}

// addHandler abonne un gestionnaire d'evenement (methodes add_*).
func (c com) addHandler(idx int, handler uintptr) error {
	var token int64
	r, _, _ := syscall.SyscallN(c.fn(idx), c.this(), handler, uintptr(unsafe.Pointer(&token)))
	return hresult(r)
}

func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

func hresult(r uintptr) error {
	if int32(r) < 0 {
		return fmt.Errorf("HRESULT 0x%08X", uint32(r))
	}
	return nil
}

// putBounds transmet le rectangle d'affichage du controleur. RECT (16
// octets) est passe par adresse en x64 et dans deux registres en ARM64.
func putBounds(ctl com, r win.RECT) error {
	var res uintptr
	switch runtime.GOARCH {
	case "amd64":
		res, _, _ = syscall.SyscallN(ctl.fn(ctlPutBounds), ctl.this(), uintptr(unsafe.Pointer(&r)))
		runtime.KeepAlive(&r)
	case "arm64":
		lo := uint64(uint32(r.Left)) | uint64(uint32(r.Top))<<32
		hi := uint64(uint32(r.Right)) | uint64(uint32(r.Bottom))<<32
		res, _, _ = syscall.SyscallN(ctl.fn(ctlPutBounds), ctl.this(), uintptr(lo), uintptr(hi))
	default:
		return fmt.Errorf("architecture %s non prise en charge", runtime.GOARCH)
	}
	return hresult(res)
}

// colorArg code une COREWEBVIEW2_COLOR (octets A, R, G, B), passee par valeur.
func colorArg(a, r, g, b uint8) uintptr {
	return uintptr(a) | uintptr(r)<<8 | uintptr(g)<<16 | uintptr(b)<<24
}

// newMemStream copie des octets dans un flux COM en memoire, forme attendue
// par WebView2 pour le corps d'une reponse.
func newMemStream(data []byte) (com, error) {
	var ptr uintptr
	if len(data) > 0 {
		ptr = uintptr(unsafe.Pointer(&data[0]))
	}
	r, _, _ := procSHCreateMemStream.Call(ptr, uintptr(len(data)))
	runtime.KeepAlive(data)
	if r == 0 {
		return com{}, errors.New("SHCreateMemStream a echoue")
	}
	// Conversion par l'adresse de r : la valeur rendue est un pointeur COM,
	// que go vet refuserait de convertir directement.
	return com{*(*unsafe.Pointer)(unsafe.Pointer(&r))}, nil
}

// exeIcons extrait les icones grande et petite de rang index de
// l'executable.
func exeIcons(exePath string, index int) (large, small win.HICON) {
	if exePath == "" {
		return 0, 0
	}
	p, err := windows.UTF16PtrFromString(exePath)
	if err != nil {
		return 0, 0
	}
	_, _, _ = procExtractIconExW.Call(uintptr(unsafe.Pointer(p)), uintptr(index),
		uintptr(unsafe.Pointer(&large)), uintptr(unsafe.Pointer(&small)), 1)
	return large, small
}

// callbackLog recoit les paniques survenues dans un rappel natif.
var callbackLog atomic.Pointer[slog.Logger]

// recoverCallback empeche une panique dans un rappel appele par WebView2 de
// remonter dans le code natif, ce qui terminerait le processus, et avec lui
// la surveillance.
func recoverCallback(name string) {
	if r := recover(); r != nil {
		log := callbackLog.Load()
		if log == nil {
			log = slog.Default()
		}
		log.Error("panique dans un rappel WebView2", "rappel", name, "panique", r, "pile", string(debug.Stack()))
	}
}
