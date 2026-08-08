//go:build windows

package procevents

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"golang.org/x/sys/windows"

	"procwatch/internal/proc"
)

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procSetWinEventHook      = user32.NewProc("SetWinEventHook")
	procUnhookWinEvent       = user32.NewProc("UnhookWinEvent")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procPeekMessageW         = user32.NewProc("PeekMessageW")
	procPostThreadMessageW   = user32.NewProc("PostThreadMessageW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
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

// hookSession relie les rappels, partages par tout le processus, a la
// souscription courante. Elle porte les criteres de titre des regles et
// l'ensemble des fenetres qui y correspondent actuellement : le moteur n'est
// reveille que lorsqu'une fenetre entre dans cet ensemble ou en sort, jamais
// pour le bruit ambiant du bureau (fenetres etrangeres, titres qui defilent).
type hookSession struct {
	wake    func(string)
	filters []proc.TextFilter

	// mu protege tracked : pendant un bref recouvrement de souscriptions,
	// l'ancien thread de hooks et le nouveau peuvent invoquer le rappel.
	mu      sync.Mutex
	tracked map[uintptr]struct{}
}

func (s *hookSession) matchesTitle(title string) bool {
	if title == "" {
		return false
	}
	for _, f := range s.filters {
		if f.Matches(title) {
			return true
		}
	}
	return false
}

// track ajoute une fenetre a l'ensemble et indique si elle n'y etait pas.
func (s *hookSession) track(hwnd uintptr) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tracked[hwnd]; ok {
		return false
	}
	s.tracked[hwnd] = struct{}{}
	return true
}

// untrack retire une fenetre de l'ensemble et indique si elle y etait.
func (s *hookSession) untrack(hwnd uintptr) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.tracked[hwnd]; !ok {
		return false
	}
	delete(s.tracked, hwnd)
	return true
}

// hookTarget est la souscription active. Le rappel lit ce pointeur depuis le
// thread des hooks pendant que le moteur peut resilier : acces atomique.
var hookTarget atomic.Pointer[hookSession]

// winEventCallback et enumCallback sont les uniques tremplins du processus :
// windows.NewCallback alloue une structure jamais liberee, en creer un par
// souscription epuiserait le quota.
var winEventCallback = windows.NewCallback(onWinEvent)
var enumCallback = windows.NewCallback(onEnumWindow)

// enumTarget recoit les fenetres deja presentes lors de l'amorcage d'une
// souscription. Protege par enumMu, utilise uniquement pendant EnumWindows.
var (
	enumMu     sync.Mutex
	enumTarget *hookSession
)

// onWinEvent recoit les evenements d'accessibilite. Il filtre le bruit puis
// ne reveille le moteur que sur une transition : une fenetre dont le titre se
// met a correspondre a une regle, ou une fenetre suivie qui disparait ou dont
// le titre cesse de correspondre.
//
// Cas limite assume : une fenetre qui passerait directement d'un critere de
// titre a un autre reste dans l'ensemble sans reveil ; le balayage de
// securite du moteur rattrape cette double transition, rarissime.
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

	switch uint32(event) {
	case eventObjectShow, eventObjectNameChange:
		if !windows.IsWindowVisible(windows.HWND(hwnd)) {
			if s.untrack(hwnd) {
				s.wake("")
			}
			return 0
		}
		if s.matchesTitle(windowTitle(hwnd)) {
			if s.track(hwnd) {
				s.wake("")
			}
		} else if s.untrack(hwnd) {
			s.wake("")
		}
	case eventObjectDestroy, eventObjectHide:
		if s.untrack(hwnd) {
			s.wake("")
		}
	}
	return 0
}

// onEnumWindow amorce l'ensemble des fenetres suivies avec celles qui
// correspondent deja aux criteres au moment de la souscription : sans cela,
// la disparition d'une fenetre anterieure a la souscription passerait
// inapercue jusqu'au balayage de securite.
func onEnumWindow(hwnd windows.HWND, _ uintptr) uintptr {
	s := enumTarget
	if s == nil {
		return 1
	}
	if !windows.IsWindowVisible(hwnd) {
		return 1
	}
	if s.matchesTitle(windowTitle(uintptr(hwnd))) {
		s.track(uintptr(hwnd))
	}
	return 1
}

// windowTitle retourne le titre d'une fenetre. Pour une fenetre d'un autre
// processus, GetWindowText lit le titre en cache sans envoyer de message :
// l'appel est sans danger depuis le rappel du hook.
func windowTitle(hwnd uintptr) string {
	length, _, _ := procGetWindowTextLengthW.Call(hwnd)
	if length == 0 {
		return ""
	}
	buf := make([]uint16, length+1)
	copied, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if copied == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:copied])
}

// startWinEventHooks installe les hooks de fenetres sur un thread dedie qui
// pompe les messages (exigence de WINEVENT_OUTOFCONTEXT). L'erreur retournee
// est celle de l'installation ; la vie du thread s'arrete a la fermeture de
// stop.
func startWinEventHooks(stop <-chan struct{}, filters []proc.TextFilter, wake func(string)) error {
	ready := make(chan error, 1)

	go func() {
		// Thread dedie, jamais rendu au sequenceur : les hooks doivent etre
		// retires depuis le thread qui les a poses.
		runtime.LockOSThread()

		session := &hookSession{
			wake:    wake,
			filters: filters,
			tracked: map[uintptr]struct{}{},
		}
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

		// Amorcage : les fenetres deja conformes entrent dans l'ensemble.
		// Les hooks sont deja poses, un evenement simultane sera simplement
		// traite une fois la pompe demarree.
		enumMu.Lock()
		enumTarget = session
		_ = windows.EnumWindows(enumCallback, nil)
		enumTarget = nil
		enumMu.Unlock()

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
