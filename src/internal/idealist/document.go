// Package idealist lit et ecrit les listes d'idees d'IdeaList : des listes de
// taches Markdown ("- [ ] texte", "- [x] texte"), un niveau d'indentation par
// sous-idee, dans un fichier .md ordinaire.
//
// La lecture est sans perte : une ligne que l'on ne modifie pas est reecrite
// a l'octet pres, marque d'ordre des octets (BOM) et fins de ligne comprises.
// Le texte libre du fichier (titres, paragraphes, tableaux) est conserve tel
// quel : seules les lignes de la liste sont touchees.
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

	line   int    // rang de la ligne dans le document
	marker string // "-", "*" ou "+", conserve a la reecriture
}

// Document est un fichier de liste d'idees.
type Document struct {
	// Title est le premier titre de niveau 1 ("# ..."), vide s'il n'y en a pas.
	Title string
	// Items sont les idees, dans l'ordre du fichier.
	Items []Item

	lines    []string // sans fin de ligne
	eol      string
	bom      bool
	finalEOL bool
	unit     string // indentation d'un niveau
}

var (
	reTask  = regexp.MustCompile(`^([ \t]*)([-*+])[ \t]+\[([ xX])\](?:[ \t]+(.*?))?[ \t]*$`)
	reTitle = regexp.MustCompile(`^#[ \t]+(.+?)[ \t]*#*[ \t]*$`)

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

// reindex reconstruit titre et idees a partir des lignes. Un niveau ne peut
// depasser celui de l'idee precedente que d'un cran, comme en Markdown.
func (d *Document) reindex() {
	d.Title = ""
	d.Items = d.Items[:0]
	unit := indentWidth(d.unit)
	if unit == 0 {
		unit = 2
	}
	for i, l := range d.lines {
		if d.Title == "" {
			if m := reTitle.FindStringSubmatch(l); m != nil {
				d.Title = m[1]
				continue
			}
		}
		m := reTask.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		level := (indentWidth(m[1]) + unit/2) / unit
		maxLevel := 0
		if n := len(d.Items); n > 0 {
			maxLevel = d.Items[n-1].Level + 1
		}
		if level > maxLevel {
			level = maxLevel
		}
		d.Items = append(d.Items, Item{
			Level:  level,
			Done:   m[3] != " ",
			Text:   m[4],
			line:   i,
			marker: m[2],
		})
	}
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

// cleanText ramene une saisie a une seule ligne.
func cleanText(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s)
	return strings.TrimSpace(s)
}
