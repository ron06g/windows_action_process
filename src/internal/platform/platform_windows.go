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

	procCreateMutexW    = kernel32.NewProc("CreateMutexW")
	procMessageBoxW     = user32.NewProc("MessageBoxW")
	procShellExecuteW   = shell32.NewProc("ShellExecuteW")
	procShellExecuteExW = shell32.NewProc("ShellExecuteExW")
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
func OpenWithDefaultApp(path string) error { return OpenWithVerb(path, "open") }

// EditFile ouvre un fichier dans l'editeur que Windows lui associe (verbe
// "edit"), a defaut propose la boite « Ouvrir avec ». Le verbe "open"
// pourrait designer ProcWatch lui-meme.
func EditFile(path string) error {
	if err := OpenWithVerb(path, "edit"); err == nil {
		return nil
	}
	return OpenWithVerb(path, "openas")
}

// OpenWithVerb execute un verbe du shell (open, edit, openas...) sur un
// fichier.
func OpenWithVerb(path, verbName string) error {
	verb, err := windows.UTF16PtrFromString(verbName)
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

// shellExecuteInfo reproduit la structure SHELLEXECUTEINFOW (agencement x64).
type shellExecuteInfo struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x00000040
	errorCancelled        = syscall.Errno(1223)
)

// ErrElevationCancelled signale que l'utilisateur a refuse l'invite UAC.
var ErrElevationCancelled = errors.New("elevation refusee par l'utilisateur")

// RunElevated lance un executable via le verbe "runas" (invite UAC), attend sa
// terminaison et retourne son code de sortie. Sert au mode assistant qui ecrit
// les reglages machine (demarrage automatique pour tous les utilisateurs).
func RunElevated(exe string, args []string) (int, error) {
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return 0, err
	}
	file, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return 0, err
	}
	params, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(args))
	if err != nil {
		return 0, err
	}

	info := shellExecuteInfo{
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		nShow:        swShowNormal,
	}
	info.cbSize = uint32(unsafe.Sizeof(info))

	ret, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&info)))
	runtime.KeepAlive(verb)
	runtime.KeepAlive(file)
	runtime.KeepAlive(params)

	if ret == 0 {
		var errno syscall.Errno
		if errors.As(callErr, &errno) && errno == errorCancelled {
			return 0, ErrElevationCancelled
		}
		return 0, fmt.Errorf("lancement eleve de %s : %w", exe, callErr)
	}
	if info.hProcess == 0 {
		// Pas de handle : impossible d'attendre, on considere l'action lancee.
		return 0, nil
	}
	defer func() { _ = windows.CloseHandle(info.hProcess) }()

	if _, err := windows.WaitForSingleObject(info.hProcess, windows.INFINITE); err != nil {
		return 0, fmt.Errorf("attente du processus eleve : %w", err)
	}
	var code uint32
	if err := windows.GetExitCodeProcess(info.hProcess, &code); err != nil {
		return 0, fmt.Errorf("code de sortie du processus eleve : %w", err)
	}
	return int(code), nil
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
