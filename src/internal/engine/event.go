package engine

import "procwatch/internal/config"

// EventKind identifie la transition a l'origine d'une execution.
type EventKind int

const (
	// EventInit : le processus n'est pas apparu pendant le delai de grace qui
	// suit le demarrage de ProcWatch.
	EventInit EventKind = iota
	// EventStart : le processus vient d'apparaitre.
	EventStart
	// EventStop : le processus vient de disparaitre.
	EventStop
)

// String retourne l'identifiant technique, utilise dans le journal.
func (k EventKind) String() string {
	switch k {
	case EventInit:
		return "init"
	case EventStart:
		return "start"
	case EventStop:
		return "stop"
	default:
		return "inconnu"
	}
}

// Label retourne le libelle affiche a l'utilisateur.
func (k EventKind) Label() string {
	switch k {
	case EventInit:
		return "Initialisation"
	case EventStart:
		return "Demarrage"
	case EventStop:
		return "Arret"
	default:
		return "Inconnu"
	}
}

// ScriptOf retourne le script associe a la transition pour une regle donnee.
func (k EventKind) ScriptOf(w config.Watcher) string {
	switch k {
	case EventInit:
		return w.InitScript
	case EventStart:
		return w.StartScript
	case EventStop:
		return w.StopScript
	default:
		return ""
	}
}
