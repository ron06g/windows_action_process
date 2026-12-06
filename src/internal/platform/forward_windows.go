//go:build windows

package platform

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Transmission de fichiers a l'instance deja lancee : un double-clic sur un
// .md associe a ProcWatch lance un second processus, qui confie le chemin a
// la premiere instance (WM_COPYDATA vers une fenetre de messages au nom de
// classe fixe) puis se termine sans rien afficher.

const (
	forwardClass  = "ProcWatchOuvrir"
	copyDataMagic = 0x50574F46 // "PWOF"
	wmCopyData    = 0x004A
	smtoBlock     = 0x0001
	smtoAbortHung = 0x0002
	msgfltAllow   = 1
	asfwAny       = ^uintptr(0)
	hwndMessage   = ^uintptr(2) // (HWND)-3
)

var (
	procFindWindowExW               = user32.NewProc("FindWindowExW")
	procSendMessageTimeoutW         = user32.NewProc("SendMessageTimeoutW")
	procAllowSetForegroundWindow    = user32.NewProc("AllowSetForegroundWindow")
	procRegisterClassExW            = user32.NewProc("RegisterClassExW")
	procCreateWindowExW             = user32.NewProc("CreateWindowExW")
	procDefWindowProcW              = user32.NewProc("DefWindowProcW")
	procChangeWindowMessageFilterEx = user32.NewProc("ChangeWindowMessageFilterEx")
	procGetModuleHandleW            = kernel32.NewProc("GetModuleHandleW")
)

type copyDataStruct struct {
	dwData uintptr
	cbData uint32
	lpData uintptr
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

// ForwardFiles transmet des fichiers a l'instance deja lancee. false si
// aucune ne les a recus (instance en cours de demarrage, par exemple).
func ForwardFiles(paths []string) bool {
	class, _ := windows.UTF16PtrFromString(forwardClass)
	hwnd, _, _ := procFindWindowExW.Call(hwndMessage, 0, uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		return false
	}
	data, err := json.Marshal(paths)
	if err != nil || len(data) == 0 {
		return false
	}
	cds := copyDataStruct{dwData: copyDataMagic, cbData: uint32(len(data)), lpData: uintptr(unsafe.Pointer(&data[0]))}
	// Ce processus vient d'etre lance par l'utilisateur : il cede a l'autre
	// le droit de passer sa fenetre au premier plan.
	procAllowSetForegroundWindow.Call(asfwAny)
	var result uintptr
	r, _, _ := procSendMessageTimeoutW.Call(hwnd, wmCopyData, 0, uintptr(unsafe.Pointer(&cds)),
		smtoBlock|smtoAbortHung, 5000, uintptr(unsafe.Pointer(&result)))
	return r != 0 && result == 1
}

var (
	listenMu      sync.Mutex
	listenHandler func([]string)
	// forwardProc est l'unique tremplin du processus (windows.NewCallback
	// alloue une structure jamais liberee).
	forwardProc = windows.NewCallback(forwardWndProc)
)

// pointerAt convertit une adresse rendue par l'API en pointeur, sans la
// conversion directe uintptr -> unsafe.Pointer que go vet signale.
func pointerAt(addr uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&addr))
}

func forwardWndProc(hwnd, msg, wparam, lparam uintptr) uintptr {
	if uint32(msg) == wmCopyData {
		cds := (*copyDataStruct)(pointerAt(lparam))
		if cds.dwData != copyDataMagic || cds.cbData == 0 || cds.cbData > 1<<20 {
			return 0
		}
		// Les donnees ne valent que pendant l'appel : copie immediate.
		data := append([]byte(nil), unsafe.Slice((*byte)(pointerAt(cds.lpData)), cds.cbData)...)
		var paths []string
		if json.Unmarshal(data, &paths) != nil {
			return 0
		}
		listenMu.Lock()
		fn := listenHandler
		listenMu.Unlock()
		if fn != nil {
			fn(paths)
		}
		return 1
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

// ListenFiles cree la fenetre qui recoit les fichiers transmis par une autre
// instance. A appeler depuis le fil de la boucle de messages de
// l'interface, une seule fois ; fn y est appelee pendant que l'expediteur
// attend : elle doit rendre la main vite.
func ListenFiles(fn func([]string)) error {
	listenMu.Lock()
	defer listenMu.Unlock()
	if listenHandler != nil {
		return errors.New("reception des fichiers deja active")
	}
	class, _ := windows.UTF16PtrFromString(forwardClass)
	inst, _, _ := procGetModuleHandleW.Call(0)
	wc := wndClassEx{lpfnWndProc: forwardProc, hInstance: inst, lpszClassName: class}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("RegisterClassEx : %w", err)
	}
	hwnd, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, hwndMessage, 0, inst, 0)
	if hwnd == 0 {
		return fmt.Errorf("fenetre de reception des fichiers : %w", err)
	}
	// Une instance lancee en administrateur reste joignable par l'explorateur
	// (UIPI filtrerait sinon WM_COPYDATA).
	procChangeWindowMessageFilterEx.Call(hwnd, wmCopyData, msgfltAllow, 0)
	listenHandler = fn
	return nil
}
