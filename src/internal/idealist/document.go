// Package idealist lit et ecrit les listes d'idees d'IdeaList : des listes de
// taches Markdown ("- [ ] texte", "- [x] texte"), un niveau d'indentation par
// sous-idee, dans un fichier .md ordinaire.
//
// Le fichier peut etre un document quelconque : les titres ("#" a "######")
// forment des sections, les lignes en retrait sous une idee forment sa note,
// le reste (paragraphes, tableaux, blocs de code) est du texte libre.
//
// La lecture est sans perte : une ligne que l'on ne modifie pas est reecrite
// a l'octet pres, marque d'ordre des octets (BOM) et fins de ligne comprises.
// Seules les lignes des idees et de leurs notes sont touchees.
//
// Le paquet est portable et ne depend de rien d'autre dans le projet.
package idealist

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
)

// Item est une idee de la liste.
type Item struct {
	Level int
	Done  bool
	Text  string
	// Section est le rang de la section de l'idee dans Document.Sections,
	// -1 pour une idee placee avant le premier titre.
	Section int
	// Note est le texte en retrait sous l'idee, sans son retrait commun,
	// lignes separees par "\n" ; vide s'il n'y en a pas.
	Note string
	// Start : premiere idee d'une liste (en tete du fichier, apres un titre
	// ou du texte a la marge). Elle ne peut pas devenir une sous-idee.
	Start bool

	line    int    // rang de la ligne de l'idee dans le document
	noteEnd int    // rang (exclu) de la fin de la note ; line+1 sans note
	marker  string // "-", "*" ou "+", conserve a la reecriture
}

// Section est un titre du document.
type Section struct {
	Title string
	// Level est le niveau du titre : 1 pour "#", 6 pour "######".
	Level int
	// Ideas est le nombre d'idees placees directement dans la section.
	Ideas int
	// Shown : la section contient des idees, ou l'une de ses sous-sections,
	// ou elle est vide (ni texte ni sous-section : une section qui attend
	// ses idees). Une section de texte sans idee n'est pas affichee : un
	// document ordinaire en a beaucoup.
	Shown bool

	line int
	text bool // texte libre propre a la section (hors lignes de soulignement)
}

// Document est un fichier de liste d'idees.
type Document struct {
	// Title nomme l'onglet : le titre de niveau 1 s'il est le seul et qu'il
	// precede la premiere idee ; vide sinon. Il n'est pas une section.
	Title string
	// Sections sont les autres titres, dans l'ordre du fichier.
	Sections []Section
	// Items sont les idees, dans l'ordre du fichier.
	Items []Item

	lines     []string // sans fin de ligne
	eol       string
	bom       bool
	finalEOL  bool
	unit      string // indentation d'un niveau
	titleLine int    // ligne du titre de l'onglet, -1 sans titre
}

var (
	reTask    = regexp.MustCompile(`^([ \t]*)([-*+])[ \t]+\[([ xX])\](?:[ \t]+(.*?))?[ \t]*$`)
	reHeading = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	reClosing = regexp.MustCompile(`(?:^|[ \t]+)#+$`)
	reFence   = regexp.MustCompile("^[ \t]*(`{3,}|~{3,})")
	// reRule : ligne de soulignement ou de separation ("-----", "=====",
	// "***"), decoration qui ne compte pas comme du texte.
	reRule = regexp.MustCompile(`^[ \t]*(?:(?:-[ \t]*){3,}|(?:=[ \t]*){3,}|(?:_[ \t]*){3,}|(?:\*[ \t]*){3,})$`)

	bomUTF8 = []byte{0xEF, 0xBB, 0xBF}
)

// ErrUTF16 signale un fichier encode en UTF-16, que l'on refuse de reecrire.
var ErrUTF16 = errors.New("le fichier est encodé en UTF-16 : réenregistrez-le en UTF-8")

// Parse lit un document.
func Parse(data []byte) (*Document, error) {
	d := &Document{eol: "\n", unit: "  "}
	if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
		return nil, ErrUTF16
	}
	if bytes.HasPrefix(data, bomUTF8) {
		d.bom = true
		data = data[len(bomUTF8):]
	}
	text := string(data)
	if strings.Contains(text, "\r\n") {
		d.eol = "\r\n"
	}
	if text != "" {
		d.finalEOL = strings.HasSuffix(text, "\n")
		text = strings.TrimSuffix(text, "\n")
		for _, l := range strings.Split(text, "\n") {
			d.lines = append(d.lines, strings.TrimSuffix(l, "\r"))
		}
	}
	d.unit = detectUnit(d.lines)
	d.reindex()
	return d, nil
}

// New cree un document vide portant un titre.
func New(title string) *Document {
	d := &Document{eol: "\r\n", unit: "  ", finalEOL: true}
	if title = cleanText(title); title != "" {
		d.lines = []string{"# " + title, ""}
	}
	d.reindex()
	return d
}

// Bytes reecrit le document.
func (d *Document) Bytes() []byte {
	var b bytes.Buffer
	if d.bom {
		b.Write(bomUTF8)
	}
	b.WriteString(strings.Join(d.lines, d.eol))
	if d.finalEOL && len(d.lines) > 0 {
		b.WriteString(d.eol)
	}
	return b.Bytes()
}

// Counts rend le nombre d'idees faites et le total.
func (d *Document) Counts() (done, total int) {
	for _, it := range d.Items {
		if it.Done {
			done++
		}
	}
	return done, len(d.Items)
}

// SectionTitle rend le titre de la section s, vide pour -1.
func (d *Document) SectionTitle(s int) string {
	if s < 0 || s >= len(d.Sections) {
		return ""
	}
	return d.Sections[s].Title
}

// detectUnit deduit l'indentation d'un niveau : tabulation si la liste en
// utilise, sinon le plus petit retrait non nul (2 espaces a defaut).
func detectUnit(lines []string) string {
	smallest := 0
	for _, l := range lines {
		m := reTask.FindStringSubmatch(l)
		if m == nil || m[1] == "" {
			continue
		}
		if strings.Contains(m[1], "\t") {
			return "\t"
		}
		if w := len(m[1]); smallest == 0 || w < smallest {
			smallest = w
		}
	}
	if smallest == 0 {
		return "  "
	}
	return strings.Repeat(" ", smallest)
}

func indentWidth(s string) int {
	w := 0
	for _, r := range s {
		if r == '\t' {
			w += 4
		} else {
			w++
		}
	}
	return w
}

// leadingWidth rend la largeur du retrait d'une ligne.
func leadingWidth(l string) int {
	return indentWidth(l[:len(l)-len(strings.TrimLeft(l, " \t"))])
}

func blank(l string) bool { return strings.TrimSpace(l) == "" }

// headingText rend le niveau et le texte d'un titre, sans sa sequence de
// fermeture ("## Titre ##").
func headingText(l string) (int, string, bool) {
	m := reHeading.FindStringSubmatch(l)
	if m == nil {
		return 0, "", false
	}
	return len(m[1]), strings.TrimSpace(reClosing.ReplaceAllString(m[2], "")), true
}

type lineKind uint8

const (
	kindText lineKind = iota
	kindIdea
	kindHeading
)

// classify range les lignes. Le contenu d'un bloc de code delimite (``` ou
// ~~~) n'est ni idee ni titre : un document qui montre des exemples
// "- [ ]" ne doit pas donner de fausses idees.
func (d *Document) classify() []lineKind {
	kinds := make([]lineKind, len(d.lines))
	fence := ""
	for i, l := range d.lines {
		if fence != "" {
			if m := reFence.FindStringSubmatch(l); m != nil && m[1][0] == fence[0] && len(m[1]) >= len(fence) &&
				blank(l[len(l)-len(strings.TrimLeft(l, " \t"))+len(m[1]):]) {
				fence = ""
			}
			continue
		}
		if m := reFence.FindStringSubmatch(l); m != nil {
			fence = m[1]
			continue
		}
		if reTask.MatchString(l) {
			kinds[i] = kindIdea
		} else if _, _, ok := headingText(l); ok {
			kinds[i] = kindHeading
		}
	}
	return kinds
}

// reindex reconstruit titre, sections et idees a partir des lignes.
//
// Le niveau d'une idee vient de son retrait, borne a un cran de plus que
// l'idee precedente, comme en Markdown. Un titre ou une ligne de texte a la
// marge ferment la liste : l'idee suivante est au niveau 0. Sans cette
// coupure, une sous-liste chevaucherait un titre, et supprimer ou deplacer
// son parent emporterait une idee d'une autre section.
func (d *Document) reindex() {
	d.Title = ""
	d.titleLine = -1
	d.Sections = d.Sections[:0]
	d.Items = d.Items[:0]
	unit := indentWidth(d.unit)
	if unit == 0 {
		unit = 2
	}
	kinds := d.classify()

	// Titre de l'onglet : le seul titre de niveau 1, s'il precede la
	// premiere idee.
	firstIdea, h1, h1Count := len(d.lines), -1, 0
	for i, k := range kinds {
		if k == kindIdea && firstIdea == len(d.lines) {
			firstIdea = i
		}
		if k == kindHeading {
			if lv, _, _ := headingText(d.lines[i]); lv == 1 {
				h1Count++
				h1 = i
			}
		}
	}
	if h1Count == 1 && h1 < firstIdea {
		d.titleLine = h1
		_, d.Title, _ = headingText(d.lines[h1])
	}

	section, maxLevel := -1, 0
	for i := 0; i < len(d.lines); i++ {
		l := d.lines[i]
		switch kinds[i] {
		case kindHeading:
			maxLevel = 0
			if i == d.titleLine {
				continue
			}
			lv, title, _ := headingText(l)
			d.Sections = append(d.Sections, Section{Title: title, Level: lv, line: i})
			section = len(d.Sections) - 1
		case kindIdea:
			m := reTask.FindStringSubmatch(l)
			w := indentWidth(m[1])
			level := min((w+unit/2)/unit, maxLevel)
			end := d.noteEnd(i, w, kinds)
			d.Items = append(d.Items, Item{
				Level:   level,
				Done:    m[3] != " ",
				Text:    m[4],
				Section: section,
				Note:    dedent(d.lines[i+1 : end]),
				line:    i,
				noteEnd: end,
				Start:   maxLevel == 0,
				marker:  m[2],
			})
			if section >= 0 {
				d.Sections[section].Ideas++
			}
			maxLevel = level + 1
			i = end - 1
		default:
			if !blank(l) && leadingWidth(l) == 0 {
				maxLevel = 0
			}
			if section >= 0 && !blank(l) && !reRule.MatchString(l) {
				d.Sections[section].text = true
			}
		}
	}

	// Une section est affichee si elle ou l'une de ses sous-sections a des
	// idees, ou si elle est vide : parcours a rebours, en remontant vers les
	// sections parentes.
	for s := len(d.Sections) - 1; s >= 0; s-- {
		sub := s+1 < len(d.Sections) && d.Sections[s+1].Level > d.Sections[s].Level
		if d.Sections[s].Ideas > 0 || (!d.Sections[s].text && !sub) {
			d.Sections[s].Shown = true
		}
		if !d.Sections[s].Shown {
			continue
		}
		for p := s - 1; p >= 0; p-- {
			if d.Sections[p].Level < d.Sections[s].Level {
				d.Sections[p].Shown = true
				break
			}
		}
	}
}

// noteEnd rend le rang (exclu) de la fin de la note de l'idee de la ligne i,
// de retrait w : les lignes plus en retrait qu'elle, jusqu'a la prochaine
// idee, le prochain titre ou la premiere ligne non vide moins ou aussi en
// retrait. Les lignes vides de la fin n'en font pas partie : elles restent
// des separateurs.
func (d *Document) noteEnd(i, w int, kinds []lineKind) int {
	end := i + 1
	for j := i + 1; j < len(d.lines); j++ {
		l := d.lines[j]
		if blank(l) {
			continue
		}
		if kinds[j] == kindIdea || kinds[j] == kindHeading || leadingWidth(l) <= w {
			break
		}
		end = j + 1
	}
	return end
}

// dedent rend des lignes sans leur retrait commun, separees par "\n". Les
// retraits internes sont conserves ; une tabulation compte pour 4 colonnes.
func dedent(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	common := -1
	for _, l := range lines {
		if blank(l) {
			continue
		}
		if w := leadingWidth(l); common < 0 || w < common {
			common = w
		}
	}
	out := make([]string, len(lines))
	for k, l := range lines {
		if blank(l) {
			continue
		}
		w := leadingWidth(l)
		out[k] = strings.Repeat(" ", w-common) + strings.TrimLeft(l, " \t")
	}
	return strings.Join(out, "\n")
}

// subtreeEnd rend le rang (exclu) de la fin de la sous-liste de l'idee i.
func (d *Document) subtreeEnd(i int) int {
	j := i + 1
	for j < len(d.Items) && d.Items[j].Level > d.Items[i].Level {
		j++
	}
	return j
}

func (d *Document) defaultMarker() string {
	if len(d.Items) > 0 {
		return d.Items[0].marker
	}
	return "-"
}

func (d *Document) formatLine(level int, done bool, text, marker string) string {
	box := " "
	if done {
		box = "x"
	}
	line := strings.Repeat(d.unit, level) + marker + " [" + box + "]"
	if text != "" {
		line += " " + text
	}
	return line
}

// indentString forme un retrait de largeur w : tabulations si le document
// en utilise, espaces sinon.
func (d *Document) indentString(w int) string {
	if w <= 0 {
		return ""
	}
	if d.unit == "\t" {
		return strings.Repeat("\t", w/4) + strings.Repeat(" ", w%4)
	}
	return strings.Repeat(" ", w)
}

// shift decale le retrait d'une ligne non vide de delta colonnes.
func (d *Document) shift(l string, delta int) string {
	if delta == 0 || blank(l) {
		return l
	}
	return d.indentString(max(0, leadingWidth(l)+delta)) + strings.TrimLeft(l, " \t")
}

// noteLines forme les lignes d'une note sous une idee de retrait w : alignees
// apres "- [ ] " (6 colonnes de plus), sans leur retrait commun, retraits
// internes conserves. Les lignes vides du debut et de la fin sont retirees.
func (d *Document) noteLines(note string, w int) []string {
	note = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(note)
	raw := strings.Split(dedent(strings.Split(note, "\n")), "\n")
	for len(raw) > 0 && blank(raw[0]) {
		raw = raw[1:]
	}
	for len(raw) > 0 && blank(raw[len(raw)-1]) {
		raw = raw[:len(raw)-1]
	}
	out := make([]string, len(raw))
	for k, l := range raw {
		if blank(l) {
			continue
		}
		out[k] = d.indentString(w+6+leadingWidth(l)) + strings.TrimRight(strings.TrimLeft(l, " \t"), " \t")
	}
	return out
}

// cleanText ramene une saisie a une seule ligne.
func cleanText(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
	return strings.TrimSpace(s)
}
