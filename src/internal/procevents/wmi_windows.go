//go:build windows

package procevents

import (
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
)

const (
	// nextEventTimeoutMs borne chaque attente : NextEvent rend la main a
	// echeance, ce qui permet de verifier la demande d'arret. La valeur est
	// volontairement longue : chaque echeance est un reveil du processus pour
	// rien, seule la resiliation d'une souscription en depend (une ancienne
	// ecoute peut survivre jusqu'a ce delai apres un rechargement).
	nextEventTimeoutMs = 30000
	// maxWMIFailures coupe l'ecoute si WMI repond en erreur en continu ; le
	// moteur retombe alors de fait sur son balayage de securite.
	maxWMIFailures = 30
)

// wmiProcessQuery construit la requete de notification des changements de
// processus, restreinte aux noms surveilles : le filtrage a lieu dans WMI,
// ProcWatch ne recoit que les evenements de ses cibles. WITHIN 1 fixe la
// granularite de detection a une seconde ; c'est le fournisseur WMI qui
// compare les instantanes, pas ProcWatch.
//
// __InstanceOperationEvent couvre creation, disparition et modification en
// une seule instruction de scrutation. Le tri creation/disparition se fait a
// la reception (relevantProcessEvent) : un predicat __Class dans la requete
// est accepte par WMI mais rend la souscription muette, et une requete par
// classe d'evenement doublerait la consommation du quota de scrutation.
//
// La comparaison WQL "=" est insensible a la casse, comme le moteur.
func wmiProcessQuery(names []string) string {
	var b strings.Builder
	b.WriteString("SELECT * FROM __InstanceOperationEvent WITHIN 1 WHERE TargetInstance ISA 'Win32_Process' AND (")
	for i, n := range names {
		if i > 0 {
			b.WriteString(" OR ")
		}
		b.WriteString("TargetInstance.Name = '")
		b.WriteString(escapeWQL(n))
		b.WriteString("'")
	}
	b.WriteString(")")
	return b.String()
}

// escapeWQL protege une valeur inseree dans une chaine WQL. Les noms sont
// deja normalises (minuscules, sans chemin ni guillemets), l'echappement est
// une ceinture de securite.
func escapeWQL(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	return strings.ReplaceAll(s, `'`, `\'`)
}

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

	log.Debug("ecoute WMI : demarrage", "requete", query)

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

	log.Debug("ecoute WMI : localisateur pret", "requete", query)

	// Sans argument : machine locale, espace de noms root\cimv2.
	serviceRaw, err := oleutil.CallMethod(wbem, "ConnectServer")
	if err != nil {
		ready <- fmt.Errorf("connexion au service WMI : %w", err)
		return
	}
	service := serviceRaw.ToIDispatch()
	defer func() { _ = serviceRaw.Clear() }()

	log.Debug("ecoute WMI : service connecte", "requete", query)

	eventsRaw, err := oleutil.CallMethod(service, "ExecNotificationQuery", query)
	if err != nil {
		ready <- fmt.Errorf("souscription WMI (%s) : %w", query, err)
		return
	}
	events := eventsRaw.ToIDispatch()
	defer func() { _ = eventsRaw.Clear() }()

	log.Debug("ecoute WMI etablie", "requete", query)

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
		if name, relevant := relevantProcessEvent(evtRaw); relevant {
			wake(name)
		}
	}
}

// relevantProcessEvent extrait le nom du processus (TargetInstance.Name) d'un
// evenement WMI et indique s'il merite un reveil, puis libere les objets COM
// traverses.
//
// Les evenements de modification sont ecartes : les compteurs d'un processus
// changent a chaque scrutation du fournisseur, un processus surveille en
// cours d'execution en produirait donc un par seconde. Seule une classe de
// modification identifiee avec certitude est ecartee : dans le doute, le
// reveil part, le moteur refiltre de toute facon.
func relevantProcessEvent(evtRaw *ole.VARIANT) (string, bool) {
	if evtRaw == nil {
		return "", false
	}
	defer func() { _ = evtRaw.Clear() }()

	evt := evtRaw.ToIDispatch()
	if evt == nil {
		return "", false
	}

	if eventClass(evt) == "__InstanceModificationEvent" {
		return "", false
	}

	tiRaw, err := oleutil.GetProperty(evt, "TargetInstance")
	if err != nil {
		return "", true
	}
	defer func() { _ = tiRaw.Clear() }()

	ti := tiRaw.ToIDispatch()
	if ti == nil {
		return "", true
	}

	nameRaw, err := oleutil.GetProperty(ti, "Name")
	if err != nil {
		return "", true
	}
	defer func() { _ = nameRaw.Clear() }()

	return nameRaw.ToString(), true
}

// eventClass retourne le nom de la classe d'un objet WMI (Path_.Class), ou
// une chaine vide s'il est illisible.
func eventClass(evt *ole.IDispatch) string {
	pathRaw, err := oleutil.GetProperty(evt, "Path_")
	if err != nil {
		return ""
	}
	defer func() { _ = pathRaw.Clear() }()

	path := pathRaw.ToIDispatch()
	if path == nil {
		return ""
	}

	classRaw, err := oleutil.GetProperty(path, "Class")
	if err != nil {
		return ""
	}
	defer func() { _ = classRaw.Clear() }()

	return classRaw.ToString()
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
