package engine

import "time"

// Status est la photographie de l'etat d'une regle, destinee a l'interface
// graphique. C'est une valeur immuable : elle peut circuler entre goroutines
// sans precaution.
type Status struct {
	ID          string
	Name        string
	Process     string
	Enabled     bool
	Running     bool
	Matches     int
	InitPending bool
	LastEvent   string
	LastChange  time.Time
	Error       string
}

// StateLabel retourne l'etat affichable dans le gestionnaire de regles.
func (s Status) StateLabel() string {
	switch {
	case s.Error != "":
		return "Erreur"
	case !s.Enabled:
		return "Desactivee"
	case s.Running:
		return "En cours"
	case s.InitPending:
		return "Attente init"
	default:
		return "Absent"
	}
}

// Snapshot regroupe l'etat global publie apres chaque cycle.
type Snapshot struct {
	Enabled  bool
	At       time.Time
	Statuses []Status
	// ListError contient l'erreur du dernier inventaire, si echec.
	ListError string
}

// ActiveCount retourne le nombre de regles actives.
func (s Snapshot) ActiveCount() int {
	n := 0
	for _, st := range s.Statuses {
		if st.Enabled {
			n++
		}
	}
	return n
}

// RunningCount retourne le nombre de regles dont le processus est present.
func (s Snapshot) RunningCount() int {
	n := 0
	for _, st := range s.Statuses {
		if st.Enabled && st.Running {
			n++
		}
	}
	return n
}
