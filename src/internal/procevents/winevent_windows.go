//go:build windows

package procevents

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procSetWinEventHook    = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent     = user32.NewProc("UnhookWinEvent")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procPeekMessageW       = user32.NewProc("PeekMessageW")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
)

const (
	eventObjectDestroy    = 0x8001
	eventObjectShow       = 0x8002
	eventObjectHide       = 0x8003
	eventObjectNameChange = 0x800C

	winEventOutOfContext   = 0x0000
	winEventSkipOwnProcess = 0x0002

	pmNoRemove = 0x0000
	wmQuit     = 0x0012
)

// winMsg reproduit la structure MSG de l'API Windows (agencement x64).
type winMsg struct {
	hwnd    uintptr
	message uint32
	_       uint32
	wparam  uintptr
	lparam  uintptr
	time    uint32
	pt      [2]int32
}

// hookSession relie le rappel, partage par tout le processus, a la
// souscription courante.
type hookSession struct {
	wake func(string)
}

// hookTarget est la souscription active. Le rappel lit ce pointeur depuis le
// thread des hooks pendant que le moteur peut resilier : acces atomique.
var hookTarget atomic.Pointer[hookSession]

// winEventCallback est l'unique tremplin du processus : windows.NewCallback
// alloue une structure jamais liberee, en creer un par souscription epuiserait
// le quota.
var winEventCallback = windows.NewCallback(onWinEvent)

// onWinEvent recoit les evenements d'accessibilite. Il ne fait que filtrer le
// bruit evident (objets non-fenetres, changements de nom de fenetres cachees)
// puis reveille le moteur : l'anti-rafale de la boucle absorbe le reste.
func onWinEvent(hook, event, hwnd, idObject, idChild, thread, tstamp uintptr) uintptr {
	_ = hook
	_ = thread
	_ = tstamp

	// Les parametres 32 bits (DWORD, LONG) arrivent dans des registres 64 bits
	// dont la moitie haute est indefinie (convention x64) : toute comparaison
	// doit se faire apres troncature explicite.
	obj := int32(uint32(idObject))
	child := int32(uint32(idChild))

	// OBJID_WINDOW vaut 0 et CHILDID_SELF vaut 0 : tout le reste concerne des
	// objets internes (curseur, barres, elements de liste), sans interet ici.
	if obj != 0 || child != 0 || hwnd == 0 {
		return 0
	}
	s := hookTarget.Load()
	if s == nil {
		return 0
	}
	if uint32(event) == eventObjectNameChange && !windows.IsWindowVisible(windows.HWND(hwnd)) {
		return 0
	}
	s.wake("")
	return 0
}

// startWinEventHooks installe les hooks de fenetres sur un thread dedie qui
// pompe les messages (exigence de WINEVENT_OUTOFCONTEXT). L'erreur retournee
// est celle de l'installation ; la vie du thread s'arrete a la fermeture de
// stop.
func startWinEventHooks(stop <-chan struct{}, wake func(string)) error {
	ready := make(chan error, 1)

	go func() {
		// Thread dedie, jamais rendu au sequenceur : les hooks doivent etre
		// retires depuis le thread qui les a poses.
		runtime.LockOSThread()

		session := &hookSession{wake: wake}
		hookTarget.Store(session)
		// La resiliation ne doit pas ecraser une souscription plus recente :
		// echange conditionnel.
		defer hookTarget.CompareAndSwap(session, nil)

		var hooks []uintptr
		unhookAll := func() {
			for _, h := range hooks {
				_, _, _ = procUnhookWinEvent.Call(h)
			}
		}
		install := func(min, max uintptr) error {
			h, _, callErr := procSetWinEventHook.Call(
				min, max,
				0, winEventCallback,
				0, 0,
				winEventOutOfContext|winEventSkipOwnProcess,
			)
			if h == 0 {
				return fmt.Errorf("SetWinEventHook(0x%X..0x%X) : %w", min, max, callErr)
			}
			hooks = append(hooks, h)
			return nil
		}

		// Deux plages : destruction/affichage/masquage d'une part, changement
		// de titre d'autre part. Une plage unique engloberait le focus et les
		// selections, dix fois plus bavards.
		if err := install(eventObjectDestroy, eventObjectHide); err != nil {
			ready <- err
			return
		}
		if err := install(eventObjectNameChange, eventObjectNameChange); err != nil {
			unhookAll()
			ready <- err
			return
		}
		defer unhookAll()

		// PeekMessage force la creation de la file de messages du thread :
		// sans elle, PostThreadMessage echouerait et l'arret serait impossible.
		var msg winMsg
		_, _, _ = procPeekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmNoRemove)

		tid := windows.GetCurrentThreadId()
		go func() {
			<-stop
			_, _, _ = procPostThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
		}()

		ready <- nil

		// Pompe minimale : ce thread ne possede aucune fenetre, les evenements
		// des hooks sont delivres pendant GetMessage. Retour 0 = WM_QUIT,
		// retour -1 = erreur ; dans les deux cas le thread se termine.
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if r == 0 || r == ^uintptr(0) {
				return
			}
		}
	}()

	return <-ready
}
