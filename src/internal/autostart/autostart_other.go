//go:build !windows

package autostart

import "errors"

var errUnsupported = errors.New("demarrage automatique disponible uniquement sous Windows")

// Scope designe l'emplacement de l'inscription.
type Scope int

const (
	ScopeUser Scope = iota
	ScopeMachine
)

// Label retourne le libelle affiche dans l'interface et le journal.
func (s Scope) Label() string {
	if s == ScopeMachine {
		return "tous les utilisateurs"
	}
	return "session courante"
}

func EnabledAt(Scope, string) (bool, string, error) { return false, "", nil }

func EnableAt(Scope, string, string) error { return errUnsupported }

func DisableAt(Scope, string) error { return errUnsupported }
