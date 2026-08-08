// Package proc fournit l'inventaire des processus du systeme et les regles de
// correspondance entre un processus et une regle de surveillance.
//
// L'interface Prober isole completement le moteur des API Windows, ce qui
// permet de le tester avec un inventaire simule.
package proc

import (
	"regexp"
	"strings"
)

// Process est une entree de l'inventaire des processus.
type Process struct {
	PID  int32
	Name string
}

// Lister enumere les processus en cours d'execution.
type Lister interface {
	List() ([]Process, error)
}

// CmdlineResolver retourne la ligne de commande complete d'un processus.
// L'operation est nettement plus couteuse que List et peut echouer pour les
// processus appartenant a un autre utilisateur ou au systeme : l'appelant doit
// traiter l'erreur comme une simple absence d'information.
type CmdlineResolver interface {
	Cmdline(pid int32) (string, error)
}

// Prober regroupe les deux capacites.
type Prober interface {
	Lister
	CmdlineResolver
}

// RegexPrefix, place en tete d'un filtre d'arguments, indique que le reste de
// la chaine est une expression reguliere plutot qu'une simple sous-chaine.
const RegexPrefix = "re:"

// Matcher compile les criteres d'une regle une fois pour toutes, afin que la
// boucle de surveillance ne fasse plus que des comparaisons.
type Matcher struct {
	name      string // nom de fichier seul, en minuscules
	nameExe   string // idem suffixe de .exe si absent
	substring string // filtre "contient", en minuscules
	re        *regexp.Regexp
}

// NewMatcher compile les criteres d'une regle.
// Une expression reguliere invalide est signalee par une erreur ; le nom de
// processus vide egalement.
func NewMatcher(processName, cmdFilter string) (*Matcher, error) {
	m := &Matcher{name: NormalizeName(processName)}
	if m.name == "" {
		return nil, ErrEmptyProcessName
	}
	m.nameExe = m.name
	if !strings.HasSuffix(m.nameExe, ".exe") {
		m.nameExe += ".exe"
	}

	filter := strings.TrimSpace(cmdFilter)
	switch {
	case filter == "":
		// aucun filtre
	case strings.HasPrefix(strings.ToLower(filter), RegexPrefix):
		expr := strings.TrimSpace(filter[len(RegexPrefix):])
		re, err := regexp.Compile("(?i)" + expr)
		if err != nil {
			return nil, err
		}
		m.re = re
	default:
		m.substring = strings.ToLower(filter)
	}
	return m, nil
}

// NeedsCmdline indique si la regle impose de lire la ligne de commande des
// processus candidats. Sans filtre, cette lecture couteuse est evitee.
func (m *Matcher) NeedsCmdline() bool {
	return m != nil && (m.substring != "" || m.re != nil)
}

// Names retourne les cles d'indexation du matcher : le nom tel que saisi et sa
// variante suffixee de .exe. Permet de construire un index nom -> regles et de
// ne parcourir la liste des processus qu'une seule fois.
func (m *Matcher) Names() []string {
	if m == nil {
		return nil
	}
	if m.name == m.nameExe {
		return []string{m.name}
	}
	return []string{m.name, m.nameExe}
}

// MatchesName compare un nom de processus aux criteres, sans tenir compte de
// la casse ni du chemin.
func (m *Matcher) MatchesName(candidate string) bool {
	if m == nil {
		return false
	}
	c := NormalizeName(candidate)
	return c != "" && (c == m.name || c == m.nameExe)
}

// MatchesCmdline applique le filtre d'arguments. Une ligne de commande vide
// (droits insuffisants) ne peut pas satisfaire un filtre non vide.
func (m *Matcher) MatchesCmdline(cmdline string) bool {
	if m == nil {
		return false
	}
	if !m.NeedsCmdline() {
		return true
	}
	if cmdline == "" {
		return false
	}
	if m.re != nil {
		return m.re.MatchString(cmdline)
	}
	return strings.Contains(strings.ToLower(cmdline), m.substring)
}

// NormalizeName ramene un nom de processus a sa forme canonique : nom de
// fichier seul, sans guillemets, en minuscules.
//
// Les separateurs sont traites explicitement (et non via path/filepath) pour
// que le comportement soit identique quelle que soit la plateforme de test.
func NormalizeName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"`)
	s = strings.TrimSpace(s)
	if i := strings.LastIndexAny(s, `\/`); i >= 0 {
		s = s[i+1:]
	}
	return strings.ToLower(strings.TrimSpace(s))
}
