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
	// ParentPID permet de reconstituer l'arborescence des processus.
	ParentPID int32
}

// Window est une fenetre de premier niveau appartenant a un processus.
//
// Seules les fenetres visibles et pourvues d'un titre sont retournees : ce
// sont celles que l'utilisateur voit et designe. Une fenetre reduite reste
// visible au sens de Windows, elle continue donc de satisfaire un critere.
type Window struct {
	PID   int32
	Title string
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

// WindowLister enumere les fenetres de premier niveau du bureau.
type WindowLister interface {
	Windows() ([]Window, error)
}

// Prober regroupe les trois capacites.
type Prober interface {
	Lister
	CmdlineResolver
	WindowLister
}

// RegexPrefix, place en tete d'un critere textuel, indique que le reste de la
// chaine est une expression reguliere plutot qu'une simple sous-chaine.
const RegexPrefix = "re:"

// Criteria regroupe les criteres de detection d'une regle. La structure evite
// d'avoir a modifier la signature de NewMatcher a chaque nouveau critere.
type Criteria struct {
	ProcessName string
	CmdFilter   string
	WindowTitle string
}

// TextFilter applique un critere textuel : sous-chaine insensible a la casse,
// ou expression reguliere si le critere est prefixe par "re:".
//
// Le type est exporte pour que la fenetre de recherche de l'interface applique
// exactement les memes regles que le moteur : ce que l'utilisateur teste est
// alors litteralement ce que la surveillance fera.
type TextFilter struct {
	substring string
	re        *regexp.Regexp
}

// NewTextFilter compile un critere textuel. Un critere vide accepte tout.
func NewTextFilter(filter string) (TextFilter, error) {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return TextFilter{}, nil
	}
	if strings.HasPrefix(strings.ToLower(filter), RegexPrefix) {
		expr := strings.TrimSpace(filter[len(RegexPrefix):])
		re, err := regexp.Compile("(?i)" + expr)
		if err != nil {
			return TextFilter{}, err
		}
		return TextFilter{re: re}, nil
	}
	return TextFilter{substring: strings.ToLower(filter)}, nil
}

// Active indique qu'un critere a ete renseigne.
func (t TextFilter) Active() bool { return t.substring != "" || t.re != nil }

// Matches applique le critere. Une valeur vide ne peut satisfaire qu'un
// critere lui-meme vide.
func (t TextFilter) Matches(value string) bool {
	if !t.Active() {
		return true
	}
	if value == "" {
		return false
	}
	if t.re != nil {
		return t.re.MatchString(value)
	}
	return strings.Contains(strings.ToLower(value), t.substring)
}

// MatchesAny indique qu'au moins une des valeurs satisfait le critere.
func (t TextFilter) MatchesAny(values []string) bool {
	if !t.Active() {
		return true
	}
	for _, v := range values {
		if t.Matches(v) {
			return true
		}
	}
	return false
}

// Matcher compile les criteres d'une regle une fois pour toutes, afin que la
// boucle de surveillance ne fasse plus que des comparaisons.
type Matcher struct {
	name    string // nom de fichier seul, en minuscules
	nameExe string // idem suffixe de .exe si absent
	cmdline TextFilter
	title   TextFilter
}

// NewMatcher compile les criteres d'une regle.
// Une expression reguliere invalide est signalee par une erreur ; le nom de
// processus vide egalement.
func NewMatcher(c Criteria) (*Matcher, error) {
	m := &Matcher{name: NormalizeName(c.ProcessName)}
	if m.name == "" {
		return nil, ErrEmptyProcessName
	}
	m.nameExe = m.name
	if !strings.HasSuffix(m.nameExe, ".exe") {
		m.nameExe += ".exe"
	}

	var err error
	if m.cmdline, err = NewTextFilter(c.CmdFilter); err != nil {
		return nil, err
	}
	if m.title, err = NewTextFilter(c.WindowTitle); err != nil {
		return nil, err
	}
	return m, nil
}

// NeedsCmdline indique si la regle impose de lire la ligne de commande des
// processus candidats. Sans filtre, cette lecture couteuse est evitee.
func (m *Matcher) NeedsCmdline() bool {
	return m != nil && m.cmdline.Active()
}

// NeedsWindowTitle indique si la regle impose d'enumerer les fenetres.
func (m *Matcher) NeedsWindowTitle() bool {
	return m != nil && m.title.Active()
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
	return m.cmdline.Matches(cmdline)
}

// MatchesTitles applique le filtre de titre de fenetre : il suffit qu'une
// seule fenetre du processus corresponde.
func (m *Matcher) MatchesTitles(titles []string) bool {
	if m == nil {
		return false
	}
	return m.title.MatchesAny(titles)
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

// TitlesByPID regroupe des fenetres par processus proprietaire.
func TitlesByPID(windows []Window) map[int32][]string {
	out := make(map[int32][]string, len(windows))
	for _, w := range windows {
		if strings.TrimSpace(w.Title) == "" {
			continue
		}
		out[w.PID] = append(out[w.PID], w.Title)
	}
	return out
}
