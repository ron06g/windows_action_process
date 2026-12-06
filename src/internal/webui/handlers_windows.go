//go:build windows

package webui

import (
	"github.com/wailsapp/go-webview2/pkg/combridge"
)

// Gestionnaires COM passes a WebView2 (fin de creation du controleur,
// evenements de la vue).
//
// Ils reposent sur combridge, le pont COM de go-webview2 deja utilise par
// son chargeur : il tient un vrai compte de references et garde l'objet Go en
// vie tant que le code natif en detient une. Les tables virtuelles sont
// creees une seule fois, a l'initialisation du paquet (windows.NewCallback
// n'est jamais libere et son nombre est borne).
//
// Les identifiants d'interface proviennent de WebView2.h.

type controllerCompletedHandler interface {
	combridge.IUnknown
	onControllerCompleted(code, controller uintptr) uintptr
}

type navigationStartingHandler interface {
	combridge.IUnknown
	onNavigationStarting(sender, args uintptr) uintptr
}

type navigationCompletedHandler interface {
	combridge.IUnknown
	onNavigationCompleted(sender, args uintptr) uintptr
}

type newWindowRequestedHandler interface {
	combridge.IUnknown
	onNewWindowRequested(sender, args uintptr) uintptr
}

type resourceRequestedHandler interface {
	combridge.IUnknown
	onResourceRequested(sender, args uintptr) uintptr
}

type messageReceivedHandler interface {
	combridge.IUnknown
	onMessageReceived(sender, args uintptr) uintptr
}

type processFailedHandler interface {
	combridge.IUnknown
	onProcessFailed(sender, args uintptr) uintptr
}

func init() {
	combridge.RegisterVTable[combridge.IUnknown, controllerCompletedHandler](
		"{6c4819f3-c9b7-4260-8127-c9f5bde7f68c}",
		func(this, code, controller uintptr) (r uintptr) {
			defer recoverCallback("ControllerCompleted")
			if h := combridge.Resolve[controllerCompletedHandler](this); h != nil {
				r = h.onControllerCompleted(code, controller)
			}
			return r
		})
	combridge.RegisterVTable[combridge.IUnknown, navigationStartingHandler](
		"{9adbe429-f36d-432b-9ddc-f8881fbd76e3}",
		func(this, sender, args uintptr) (r uintptr) {
			defer recoverCallback("NavigationStarting")
			if h := combridge.Resolve[navigationStartingHandler](this); h != nil {
				r = h.onNavigationStarting(sender, args)
			}
			return r
		})
	combridge.RegisterVTable[combridge.IUnknown, navigationCompletedHandler](
		"{d33a35bf-1c49-4f98-93ab-006e0533fe1c}",
		func(this, sender, args uintptr) (r uintptr) {
			defer recoverCallback("NavigationCompleted")
			if h := combridge.Resolve[navigationCompletedHandler](this); h != nil {
				r = h.onNavigationCompleted(sender, args)
			}
			return r
		})
	combridge.RegisterVTable[combridge.IUnknown, newWindowRequestedHandler](
		"{d4c185fe-c81c-4989-97af-2d3fa7ab5651}",
		func(this, sender, args uintptr) (r uintptr) {
			defer recoverCallback("NewWindowRequested")
			if h := combridge.Resolve[newWindowRequestedHandler](this); h != nil {
				r = h.onNewWindowRequested(sender, args)
			}
			return r
		})
	combridge.RegisterVTable[combridge.IUnknown, resourceRequestedHandler](
		"{ab00b74c-15f1-4646-80e8-e76341d25d71}",
		func(this, sender, args uintptr) (r uintptr) {
			defer recoverCallback("WebResourceRequested")
			if h := combridge.Resolve[resourceRequestedHandler](this); h != nil {
				r = h.onResourceRequested(sender, args)
			}
			return r
		})
	combridge.RegisterVTable[combridge.IUnknown, messageReceivedHandler](
		"{57213f19-00e6-49fa-8e07-898ea01ecbd2}",
		func(this, sender, args uintptr) (r uintptr) {
			defer recoverCallback("WebMessageReceived")
			if h := combridge.Resolve[messageReceivedHandler](this); h != nil {
				r = h.onMessageReceived(sender, args)
			}
			return r
		})
	combridge.RegisterVTable[combridge.IUnknown, processFailedHandler](
		"{79e0aea4-990b-42d9-aa1d-0fcc2e5bc7f1}",
		func(this, sender, args uintptr) (r uintptr) {
			defer recoverCallback("ProcessFailed")
			if h := combridge.Resolve[processFailedHandler](this); h != nil {
				r = h.onProcessFailed(sender, args)
			}
			return r
		})
}

// closer est la partie commune des objets combridge, quel que soit leur type.
type closer interface{ Close() error }

// windowHandlers regroupe les objets COM d'une fenetre. Chacun est expose a
// WebView2 sous l'interface voulue ; tous renvoient a la meme fenetre.
type windowHandlers struct {
	controllerCompleted uintptr
	navigationStarting  uintptr
	navigationCompleted uintptr
	newWindowRequested  uintptr
	resourceRequested   uintptr
	messageReceived     uintptr
	processFailed       uintptr

	objects []closer
}

func newWindowHandlers(w *Window) *windowHandlers {
	e := &windowEvents{w: w}
	h := &windowHandlers{}

	cc := combridge.New[controllerCompletedHandler](e)
	ns := combridge.New[navigationStartingHandler](e)
	nc := combridge.New[navigationCompletedHandler](e)
	nw := combridge.New[newWindowRequestedHandler](e)
	rr := combridge.New[resourceRequestedHandler](e)
	mr := combridge.New[messageReceivedHandler](e)
	pf := combridge.New[processFailedHandler](e)

	h.controllerCompleted = cc.Ref()
	h.navigationStarting = ns.Ref()
	h.navigationCompleted = nc.Ref()
	h.newWindowRequested = nw.Ref()
	h.resourceRequested = rr.Ref()
	h.messageReceived = mr.Ref()
	h.processFailed = pf.Ref()
	h.objects = []closer{cc, ns, nc, nw, rr, mr, pf}
	return h
}

// release abandonne les references Go. Les objets restent en vie tant que
// WebView2 n'a pas rendu les siennes.
func (h *windowHandlers) release() {
	for _, o := range h.objects {
		_ = o.Close()
	}
	h.objects = nil
}

// windowEvents recoit les rappels et les transmet a la fenetre. Les
// arguments sont des pointeurs COM empruntes, valables le temps du rappel.
type windowEvents struct{ w *Window }

func (e *windowEvents) onControllerCompleted(code, controller uintptr) uintptr {
	e.w.controllerCompleted(code, comFrom(controller))
	return 0
}

func (e *windowEvents) onNavigationStarting(_, args uintptr) uintptr {
	e.w.navigationStarting(comFrom(args))
	return 0
}

func (e *windowEvents) onNavigationCompleted(_, args uintptr) uintptr {
	e.w.navigationCompleted(comFrom(args))
	return 0
}

func (e *windowEvents) onNewWindowRequested(_, args uintptr) uintptr {
	e.w.newWindowRequested(comFrom(args))
	return 0
}

func (e *windowEvents) onResourceRequested(_, args uintptr) uintptr {
	e.w.resourceRequested(comFrom(args))
	return 0
}

func (e *windowEvents) onMessageReceived(_, args uintptr) uintptr {
	e.w.messageReceived(comFrom(args))
	return 0
}

func (e *windowEvents) onProcessFailed(_, args uintptr) uintptr {
	e.w.processFailed(comFrom(args))
	return 0
}
