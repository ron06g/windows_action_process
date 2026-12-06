package jsonview

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// Fold est un repli de la vue lisible : les lignes Start+1 a End (indices
// a partir de 0) se masquent, la ligne Start affiche alors Summary.
type Fold struct {
	Start   int    `json:"debut"`
	End     int    `json:"fin"`
	Summary string `json:"resume"`
}

// Pretty est la vue lisible d'un document.
type Pretty struct {
	Lines []string `json:"lignes"`
	Folds []Fold   `json:"plis"`
}

// Text rend la vue lisible comme texte, lignes separees par "\n".
func (p Pretty) Text() string { return strings.Join(p.Lines, "\n") }

// Format met en forme un document avec l'indentation donnee et renseigne la
// ligne lisible de chaque noeud. Les valeurs simples sont reprises telles
// qu'ecrites (nombres, echappements).
func Format(root *Node, indent string) Pretty {
	f := &formatter{indent: indent}
	f.node(root, 0, "", true)
	return Pretty{Lines: f.lines, Folds: f.folds}
}

type formatter struct {
	indent string
	lines  []string
	cur    strings.Builder
	folds  []Fold
}

func (f *formatter) flush() {
	f.lines = append(f.lines, f.cur.String())
	f.cur.Reset()
}

func (f *formatter) node(n *Node, depth int, prefix string, last bool) {
	pad := strings.Repeat(f.indent, depth)
	comma := ","
	if last {
		comma = ""
	}
	n.PrettyLine = len(f.lines) + 1
	f.cur.WriteString(pad + prefix)
	if n.Kind != Object && n.Kind != Array {
		f.cur.WriteString(n.Raw + comma)
		f.flush()
		return
	}
	open, close := "{", "}"
	if n.Kind == Array {
		open, close = "[", "]"
	}
	if len(n.Children) == 0 {
		f.cur.WriteString(open + close + comma)
		f.flush()
		return
	}
	f.cur.WriteString(open)
	start := len(f.lines)
	f.flush()
	for i, c := range n.Children {
		p := ""
		if n.Kind == Object {
			p = c.KeyRaw + ": "
		}
		f.node(c, depth+1, p, i == len(n.Children)-1)
	}
	f.cur.WriteString(pad + close + comma)
	f.flush()
	f.folds = append(f.folds, Fold{Start: start, End: len(f.lines) - 1, Summary: Summary(n)})
}

// Compact ecrit un document sans aucun espace.
func Compact(root *Node) string {
	var b strings.Builder
	compact(&b, root)
	return b.String()
}

func compact(b *strings.Builder, n *Node) {
	switch n.Kind {
	case Object, Array:
		open, close := byte('{'), byte('}')
		if n.Kind == Array {
			open, close = '[', ']'
		}
		b.WriteByte(open)
		for i, c := range n.Children {
			if i > 0 {
				b.WriteByte(',')
			}
			if n.Kind == Object {
				b.WriteString(c.KeyRaw)
				b.WriteByte(':')
			}
			compact(b, c)
		}
		b.WriteByte(close)
	default:
		b.WriteString(n.Raw)
	}
}

// SortKeys rend une copie du document dont les cles de chaque objet sont
// triees (ordre des octets, stable pour les doublons).
func SortKeys(n *Node) *Node {
	cp := *n
	cp.Children = make([]*Node, len(n.Children))
	for i, c := range n.Children {
		cp.Children[i] = SortKeys(c)
	}
	if cp.Kind == Object {
		sort.SliceStable(cp.Children, func(i, j int) bool { return cp.Children[i].Key < cp.Children[j].Key })
	}
	return &cp
}

// hintKeys sont les cles dont la valeur resume un objet replie.
var hintKeys = []string{"name", "nom", "title", "titre", "label", "libelle", "id"}

// Summary resume un objet ou un tableau, par exemple « 9 cles » suivi de la valeur de sa cle "name".
func Summary(n *Node) string {
	switch n.Kind {
	case Object:
		s := plural(len(n.Children), "clé", "clés")
		if h := hint(n); h != "" {
			s += " · « " + h + " »"
		}
		return s
	case Array:
		return plural(len(n.Children), "élément", "éléments")
	}
	return ""
}

func plural(n int, one, many string) string {
	if n <= 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func hint(n *Node) string {
	for _, k := range hintKeys {
		for _, c := range n.Children {
			if c.Kind == String && strings.EqualFold(c.Key, k) {
				return truncate(decode(c.Raw), 40)
			}
		}
	}
	return ""
}

func decode(raw string) string {
	var s string
	if json.Unmarshal([]byte(raw), &s) != nil {
		return raw
	}
	return s
}

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

var identRe = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*$`)

// childPath rend le chemin d'un enfant : $.cle, $["cle speciale"], $[3].
func childPath(parent string, n *Node, index int, inArray bool) string {
	if inArray {
		return fmt.Sprintf("%s[%d]", parent, index)
	}
	if identRe.MatchString(n.Key) {
		return parent + "." + n.Key
	}
	return parent + "[" + n.KeyRaw + "]"
}

// Item est un noeud tel que l'arborescence l'affiche.
type Item struct {
	Indices    []int  `json:"indices"`
	Label      string `json:"cle"`
	Kind       Kind   `json:"type"`
	Preview    string `json:"apercu,omitempty"`
	Count      int    `json:"nombre"`
	Hint       string `json:"indice,omitempty"`
	Path       string `json:"chemin"`
	Line       int    `json:"ligne"`
	PrettyLine int    `json:"ligneLisible"`
	Dup        bool   `json:"doublon,omitempty"`
}

// Lookup rend le noeud designe par ses rangs successifs depuis la racine,
// et son chemin.
func Lookup(root *Node, indices []int) (*Node, string, bool) {
	n, path := root, "$"
	for _, i := range indices {
		if i < 0 || i >= len(n.Children) {
			return nil, "", false
		}
		path = childPath(path, n.Children[i], i, n.Kind == Array)
		n = n.Children[i]
	}
	return n, path, true
}

func item(n *Node, indices []int, path string, label string) Item {
	it := Item{Indices: indices, Label: label, Kind: n.Kind, Count: len(n.Children),
		Path: path, Line: n.Line, PrettyLine: n.PrettyLine, Dup: n.DupKey}
	switch n.Kind {
	case Object, Array:
		it.Hint = hint(n)
	default:
		it.Preview = truncate(n.Raw, 60)
	}
	return it
}

// Root rend l'element racine de l'arborescence.
func Root(root *Node) Item { return item(root, []int{}, "$", "racine") }

// Children rend les enfants d'un noeud pour l'arborescence.
func Children(root *Node, indices []int) ([]Item, bool) {
	n, path, ok := Lookup(root, indices)
	if !ok {
		return nil, false
	}
	out := make([]Item, 0, len(n.Children))
	for i, c := range n.Children {
		idx := append(append([]int{}, indices...), i)
		label := c.Key
		if n.Kind == Array {
			label = fmt.Sprintf("[%d]", i)
		}
		out = append(out, item(c, idx, childPath(path, c, i, n.Kind == Array), label))
	}
	return out, true
}

// Find rend les noeuds dont la cle contient query (sans distinction de
// casse), au plus limit.
func Find(root *Node, query string, limit int) []Item {
	q := strings.ToLower(query)
	var out []Item
	var walk func(n *Node, indices []int, path string)
	walk = func(n *Node, indices []int, path string) {
		for i, c := range n.Children {
			if len(out) >= limit {
				return
			}
			idx := append(append([]int{}, indices...), i)
			p := childPath(path, c, i, n.Kind == Array)
			if n.Kind == Object && strings.Contains(strings.ToLower(c.Key), q) {
				out = append(out, item(c, idx, p, c.Key))
			}
			walk(c, idx, p)
		}
	}
	walk(root, []int{}, "$")
	return out
}

// Stats decrit un document.
type Stats struct {
	Bytes         int      `json:"octets"`
	Lines         int      `json:"lignes"`
	Chars         int      `json:"caracteres"`
	Keys          int      `json:"cles"`
	UniqueKeys    int      `json:"clesUniques"`
	Objects       int      `json:"objets"`
	Arrays        int      `json:"tableaux"`
	MaxDepth      int      `json:"profondeur"`
	Strings       int      `json:"chaines"`
	Numbers       int      `json:"nombres"`
	Bools         int      `json:"booleens"`
	Nulls         int      `json:"nuls"`
	LongestString int      `json:"plusLongueChaine"`
	LongestPath   string   `json:"cheminPlusLongue,omitempty"`
	Duplicates    []string `json:"doublons"`
}

// ComputeStats calcule les statistiques d'un document valide.
func ComputeStats(text string, root *Node) Stats {
	st := Stats{Bytes: len(text), Chars: utf8.RuneCountInString(text), Duplicates: []string{}}
	if text != "" {
		st.Lines = strings.Count(text, "\n") + 1
	}
	keys := map[string]bool{}
	var walk func(n *Node, depth int, path string)
	walk = func(n *Node, depth int, path string) {
		switch n.Kind {
		case Object:
			st.Objects++
		case Array:
			st.Arrays++
		case String:
			st.Strings++
			if l := utf8.RuneCountInString(decode(n.Raw)); l > st.LongestString {
				st.LongestString, st.LongestPath = l, path
			}
		case Number:
			st.Numbers++
		case Bool:
			st.Bools++
		case Null:
			st.Nulls++
		}
		// Profondeur : objets et tableaux imbriques ; un objet plat vaut 1.
		if n.Kind == Object || n.Kind == Array {
			st.MaxDepth = max(st.MaxDepth, depth+1)
		}
		for i, c := range n.Children {
			p := childPath(path, c, i, n.Kind == Array)
			if n.Kind == Object {
				st.Keys++
				keys[c.Key] = true
				if c.DupKey {
					st.Duplicates = append(st.Duplicates, p)
				}
			}
			walk(c, depth+1, p)
		}
	}
	walk(root, 0, "$")
	st.UniqueKeys = len(keys)
	return st
}
