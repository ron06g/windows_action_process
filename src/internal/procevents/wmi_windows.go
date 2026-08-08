//go:build windows

package procevents

import (
	"fmt"
	"log/slog"
	"runtime"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

// Requetes de notification WMI. WITHIN 1 fixe la granularite de detection a
// une seconde : c'est le fournisseur WMI qui compare les instantanes, pas
// ProcWatch.
const (
	wmiQueryCreation = "SELECT * FROM __InstanceCreationEvent WITHIN 1 WHERE TargetInstance ISA 'Win32_Process'"
	wmiQueryDeletion = "SELECT * FROM __InstanceDeletionEvent WITHIN 1 WHERE TargetInstance ISA 'Win32_Process'"
)

const (
	// nextEventTimeoutMs borne chaque attente : NextEvent rend la main a
	// echeance, ce qui permet de verifier la demande d'arret.
	nextEventTimeoutMs = 2000
	// maxWMIFailures coupe l'ecoute si WMI repond en erreur en continu ; le
	// moteur retombe alors de fait sur son balayage de securite.
	maxWMIFailures = 30
)

// sFalse est le HRESULT S_FALSE, retourne par CoInitializeEx lorsque le
// thread est deja initialise : ce n'est pas un echec.
const sFalse = 0x00000001

// watchWMI etablit une souscription de notification WMI puis relaie chaque
// evenement via wake. ready recoit le verdict de l'etablissement (une seule
// fois) ; la goroutine vit ensuite jusqu'a la fermeture de stop.
//
// Le thread est verrouille et jamais libere : il meurt avec la goroutine, ce
// qui garantit qu'aucun autre code Go n'herite de son etat COM.
func watchWMI(log *slog.Logger, query string, ready chan<- error, stop <-chan struct{}, wake func(string)) {
	runtime.LockOSThread()

	if err := ole.CoInitializeEx(0, ole.COINIT_MULTITHREADED); err != nil {
		var oleErr *ole.OleError
		if !asOleError(err, &oleErr) || (oleErr.Code() != ole.S_OK && oleErr.Code() != sFalse) {
			ready <- fmt.Errorf("initialisation COM : %w", err)
			return
		}
	}
	defer ole.CoUninitialize()

	locator, err := oleutil.CreateObject("WbemScripting.SWbemLocator")
	if err != nil {
		ready <- fmt.Errorf("creation du localisateur WMI : %w", err)
		return
	}
	defer locator.Release()

	wbem, err := locator.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		ready <- fmt.Errorf("interface du localisateur WMI : %w", err)
		return
	}
	defer wbem.Release()

	// Sans argument : machine locale, espace de noms root\cimv2.
	serviceRaw, err := oleutil.CallMethod(wbem, "ConnectServer")
	if err != nil {
		ready <- fmt.Errorf("connexion au service WMI : %w", err)
		return
	}
	service := serviceRaw.ToIDispatch()
	defer func() { _ = serviceRaw.Clear() }()

	eventsRaw, err := oleutil.CallMethod(service, "ExecNotificationQuery", query)
	if err != nil {
		ready <- fmt.Errorf("souscription WMI (%s) : %w", query, err)
		return
	}
	events := eventsRaw.ToIDispatch()
	defer func() { _ = eventsRaw.Clear() }()

	ready <- nil

	failures := 0
	for {
		select {
		case <-stop:
			return
		default:
		}

		began := time.Now()
		evtRaw, err := oleutil.CallMethod(events, "NextEvent", int32(nextEventTimeoutMs))
		if err != nil {
			// L'echeance du delai d'attente est le fonctionnement nominal :
			// elle se reconnait a sa duree, ce qui evite de dependre du code
			// HRESULT exact remonte par la couche d'automation.
			if time.Since(began) >= (nextEventTimeoutMs/2)*time.Millisecond {
				failures = 0
				continue
			}
			failures++
			if failures >= maxWMIFailures {
				log.Error("ecoute WMI abandonnee apres erreurs repetees ; "+
					"seul le balayage de securite detecte desormais les processus", "erreur", err)
				return
			}
			select {
			case <-stop:
				return
			case <-time.After(time.Second):
			}
			continue
		}
		failures = 0
		wake(eventProcessName(evtRaw))
	}
}

// eventProcessName extrait le nom du processus (TargetInstance.Name) d'un
// evenement WMI, puis libere les objets COM traverses. Une extraction en echec
// retourne une chaine vide : le moteur traite alors le reveil comme pertinent.
func eventProcessName(evtRaw *ole.VARIANT) string {
	if evtRaw == nil {
		return ""
	}
	defer func() { _ = evtRaw.Clear() }()

	evt := evtRaw.ToIDispatch()
	if evt == nil {
		return ""
	}

	tiRaw, err := oleutil.GetProperty(evt, "TargetInstance")
	if err != nil {
		return ""
	}
	defer func() { _ = tiRaw.Clear() }()

	ti := tiRaw.ToIDispatch()
	if ti == nil {
		return ""
	}

	nameRaw, err := oleutil.GetProperty(ti, "Name")
	if err != nil {
		return ""
	}
	defer func() { _ = nameRaw.Clear() }()

	return nameRaw.ToString()
}

// asOleError extrait un *ole.OleError d'une erreur, sans dependre du paquet
// errors : go-ole retourne ses erreurs sans encapsulation.
func asOleError(err error, target **ole.OleError) bool {
	oleErr, ok := err.(*ole.OleError)
	if ok {
		*target = oleErr
	}
	return ok
}
