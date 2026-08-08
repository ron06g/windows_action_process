//go:build windows

// Package platform regroupe les quelques appels Win32 qui ne relevent ni de
// l'interface graphique ni de la surveillance : instance unique, ouverture
// d'un fichier avec son application par defaut, boite de message precoce.
//
// Les fonctions sont resolues dynamiquement (LazySystemDLL) : le code reste
// lisible et ne depend d'aucune generation de liaison.
package platform

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")

	procCreateMutexW  = kernel32.NewProc("CreateMutexW")
	procMessageBoxW   = user32.NewProc("MessageBoxW")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

// Constantes MessageBox.
const (
	mbOK             = 0x00000000
	mbIconError      = 0x00000010
	mbIconInfo       = 0x00000040
	mbSystemModal    = 0x00001000
	mbSetForeground  = 0x00010000
	swShowNormal     = 1
	shellExecuteOKGT = 32 // ShellExecute retourne > 32 en cas de succes
)

// errorAlreadyExists est le code Win32 ERROR_ALREADY_EXISTS. La valeur est
// ecrite en clair pour ne dependre d'aucune constante de bibliotheque.
const errorAlreadyExists = syscall.Errno(183)

// SingleInstance represente le verrou d'instance unique.
type SingleInstance struct {
	handle windows.Handle
}

// AcquireSingleInstance cree un mutex nomme.
//
// already vaut true si une autre instance detient deja le verrou ; le verrou
// doit malgre tout etre libere par l'appelant (Release), le handle ayant bien
// ete ouvert.
func AcquireSingleInstance(name string) (inst *SingleInstance, already bool, err error) {
	namePtr, err := windows.UTF16PtrFromString(`Local\` + name)
	if err != nil {
		return nil, false, fmt.Errorf("nom de mutex invalide : %w", err)
	}

	handle, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	runtime.KeepAlive(namePtr)

	if handle == 0 {
		return nil, false, fmt.Errorf("creation du mutex d'instance : %w", callErr)
	}

	var errno syscall.Errno
	already = errors.As(callErr, &errno) && errno == errorAlreadyExists

	return &SingleInstance{handle: windows.Handle(handle)}, already, nil
}

// Release libere le verrou.
func (s *SingleInstance) Release() {
	if s == nil || s.handle == 0 {
		return
	}
	_ = windows.CloseHandle(s.handle)
	s.handle = 0
}

// OpenWithDefaultApp ouvre un fichier ou un dossier avec l'application
// associee (config.json dans l'editeur de texte, journal dans le bloc-notes).
func OpenWithDefaultApp(path string) error {
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}

	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(target)),
		0, 0,
		swShowNormal,
	)
	runtime.KeepAlive(verb)
	runtime.KeepAlive(target)

	if ret <= shellExecuteOKGT {
		return fmt.Errorf("ouverture de %s impossible (code %d) : %w", path, ret, callErr)
	}
	return nil
}

// MessageBox affiche une boite de dialogue native. Utilisee avant
// l'initialisation de l'interface graphique, quand walk n'est pas disponible.
func MessageBox(title, text string, isError bool) {
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	textPtr, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}

	style := uintptr(mbOK | mbSystemModal | mbSetForeground)
	if isError {
		style |= mbIconError
	} else {
		style |= mbIconInfo
	}

	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), style)
	runtime.KeepAlive(titlePtr)
	runtime.KeepAlive(textPtr)
}
