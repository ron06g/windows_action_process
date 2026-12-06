package idealist

import (
	"errors"
	"fmt"
	"strings"
)

// Ref designe une idee : rang attendu, texte, et textes de ses parents. Le
// rang suffit tant que le fichier n'a pas change ; sinon l'idee est retrouvee
// par son texte et celui de ses parents. C'est ce qui permet de rejouer une
// operation sur une version plus recente du fichier, modifiee ailleurs
// (autre poste, client de synchronisation, editeur de texte).
type Ref struct {
	Index int      `json:"index"`
	Text  string   `json:"texte"`
	Path  []string `json:"chemin,omitempty"`
}

// NewItem est une idee a inserer.
type NewItem struct {
	Text  string `json:"texte"`
	Level int    `json:"niveau"`
	Done  bool   `json:"fait"`
}

// Op est une modification demandee par la page.
type Op struct {
	// Type vaut cocher, texte, inserer, supprimer ou deplacer.
	Type string `json:"type"`
	// Cible : l'idee concernee (cocher, texte, supprimer, deplacer).
	Cible *Ref `json:"cible,omitempty"`
	// Avant : inserer ou deplacer devant cette idee ; absent, a la fin.
	Avant *Ref `json:"avant,omitempty"`
	// Niveau : niveau de la premiere idee inseree ou deplacee.
	Niveau int `json:"niveau"`
	// Fait : etat voulu (cocher). Un etat, pas une bascule : rejouer
	// l'operation donne le meme resultat.
	Fait bool `json:"fait"`
	// Texte : nouveau texte (texte).
	Texte string `json:"texte,omitempty"`
	// Idees : idees a inserer, niveaux relatifs a la premiere (inserer).
	Idees []NewItem `json:"idees,omitempty"`
}

// Result decrit l'effet d'une operation.
type Result struct {
	// Index est le rang de l'idee concernee apres l'operation.
	Index int `json:"index"`
	// Removed et After permettent d'annuler une suppression : les idees
	// retirees et celle qui les suivait.
	Removed []NewItem `json:"supprimees,omitempty"`
	After   *Ref      `json:"avant,omitempty"`
}

var (
	// ErrNotFound : l'idee visee n'existe plus dans le fichier.
	ErrNotFound = errors.New("idée introuvable : la liste a été modifiée entre-temps")
	// ErrEmptyText : une idee doit avoir un texte.
	ErrEmptyText = errors.New("le texte d'une idée ne peut pas être vide")
)

// RefOf rend la reference de l'idee i.
func (d *Document) RefOf(i int) Ref {
	return Ref{Index: i, Text: d.Items[i].Text, Path: d.path(i)}
}

// path rend les textes des parents de l'idee i, du plus haut au plus proche.
func (d *Document) path(i int) []string {
	var p []string
	level := d.Items[i].Level
	for j := i - 1; j >= 0 && level > 0; j-- {
		if d.Items[j].Level < level {
			p = append([]string{d.Items[j].Text}, p...)
			level = d.Items[j].Level
		}
	}
	return p
}

func (d *Document) matches(i int, r Ref) bool {
	if strings.TrimSpace(d.Items[i].Text) != strings.TrimSpace(r.Text) {
		return false
	}
	p := d.path(i)
	if len(p) != len(r.Path) {
		return false
	}
	for k := range p {
		if strings.TrimSpace(p[k]) != strings.TrimSpace(r.Path[k]) {
			return false
		}
	}
	return true
}

// Locate retrouve une idee : a son rang si elle y est encore, sinon par son
// texte et celui de ses parents.
func (d *Document) Locate(r Ref) (int, bool) {
	if r.Index >= 0 && r.Index < len(d.Items) && d.matches(r.Index, r) {
		return r.Index, true
	}
	for i := range d.Items {
		if d.matches(i, r) {
			return i, true
		}
	}
	return -1, false
}

func (d *Document) locate(r *Ref) (int, error) {
	if r == nil {
		return -1, errors.New("idée non précisée")
	}
	i, ok := d.Locate(*r)
	if !ok {
		return -1, ErrNotFound
	}
	return i, nil
}

// position rend le rang d'insertion devant l'idee "avant" (fin si nil).
func (d *Document) position(avant *Ref) (int, error) {
	if avant == nil {
		return len(d.Items), nil
	}
	return d.locate(avant)
}

// Apply applique une operation. Le document n'est modifie que si elle
// reussit.
func (d *Document) Apply(op Op) (Result, error) {
	switch op.Type {
	case "cocher":
		i, err := d.locate(op.Cible)
		if err != nil {
			return Result{}, err
		}
		it := d.Items[i]
		if it.Done != op.Fait {
			d.lines[it.line] = toggleBox(d.lines[it.line], op.Fait)
			d.reindex()
		}
		return Result{Index: i}, nil

	case "texte":
		i, err := d.locate(op.Cible)
		if err != nil {
			return Result{}, err
		}
		text := cleanText(op.Texte)
		if text == "" {
			return Result{}, ErrEmptyText
		}
		it := d.Items[i]
		d.lines[it.line] = d.formatLine(it.Level, it.Done, text, it.marker)
		d.reindex()
		return Result{Index: i}, nil

	case "inserer":
		pos, err := d.position(op.Avant)
		if err != nil {
			return Result{}, err
		}
		if len(op.Idees) == 0 {
			return Result{}, errors.New("aucune idée à insérer")
		}
		items := make([]NewItem, len(op.Idees))
		for k, it := range op.Idees {
			it.Text = cleanText(it.Text)
			if it.Text == "" {
				return Result{}, ErrEmptyText
			}
			items[k] = it
		}
		d.insert(pos, op.Niveau, items, nil)
		return Result{Index: pos}, nil

	case "supprimer":
		i, err := d.locate(op.Cible)
		if err != nil {
			return Result{}, err
		}
		end := d.subtreeEnd(i)
		res := Result{Index: i}
		for _, it := range d.Items[i:end] {
			res.Removed = append(res.Removed, NewItem{Text: it.Text, Level: it.Level, Done: it.Done})
		}
		if end < len(d.Items) {
			after := d.RefOf(end)
			res.After = &after
		}
		d.removeItems(i, end)
		return res, nil

	case "deplacer":
		i, err := d.locate(op.Cible)
		if err != nil {
			return Result{}, err
		}
		end := d.subtreeEnd(i)
		if op.Avant != nil {
			a, err := d.locate(op.Avant)
			if err != nil {
				return Result{}, err
			}
			if a > i && a < end {
				return Result{}, errors.New("une idée ne peut pas être déplacée dans ses propres sous-idées")
			}
		}
		moved := make([]NewItem, 0, end-i)
		markers := make([]string, 0, end-i)
		for _, it := range d.Items[i:end] {
			moved = append(moved, NewItem{Text: it.Text, Level: it.Level, Done: it.Done})
			markers = append(markers, it.marker)
		}
		backup := d.snapshot()
		d.removeItems(i, end)
		pos, err := d.position(op.Avant)
		if err != nil {
			d.restore(backup)
			return Result{}, err
		}
		d.insert(pos, op.Niveau, moved, markers)
		return Result{Index: pos}, nil
	}
	return Result{}, fmt.Errorf("opération inconnue : « %s »", op.Type)
}

// insert place des idees au rang pos. Le niveau de la premiere est borne par
// celui de l'idee qui precede (au plus un cran de plus) ; les suivantes
// gardent leur ecart relatif, borne de la meme facon.
func (d *Document) insert(pos, level int, items []NewItem, markers []string) {
	prev := -1
	if pos > 0 {
		prev = d.Items[pos-1].Level
	}
	first := items[0].Level

	lines := make([]string, len(items))
	for k, it := range items {
		lv := level + (it.Level - first)
		if k == 0 {
			lv = level
		}
		lv = max(0, min(lv, prev+1))
		prev = lv
		marker := d.defaultMarker()
		if markers != nil && markers[k] != "" {
			marker = markers[k]
		}
		lines[k] = d.formatLine(lv, it.Done, it.Text, marker)
	}

	var at int
	switch {
	case pos < len(d.Items):
		at = d.Items[pos].line
	case len(d.Items) > 0:
		at = d.Items[len(d.Items)-1].line + 1
	default:
		// Premiere idee du fichier : apres le contenu existant, separee d'un
		// paragraphe par une ligne vide.
		if n := len(d.lines); n > 0 && strings.TrimSpace(d.lines[n-1]) != "" {
			d.lines = append(d.lines, "")
		}
		at = len(d.lines)
		d.finalEOL = true
	}

	d.lines = append(d.lines[:at], append(lines, d.lines[at:]...)...)
	d.reindex()
	d.normalize()
}

// removeItems retire les lignes des idees [i, end).
func (d *Document) removeItems(i, end int) {
	drop := map[int]bool{}
	for _, it := range d.Items[i:end] {
		drop[it.line] = true
	}
	kept := d.lines[:0:0]
	for k, l := range d.lines {
		if !drop[k] {
			kept = append(kept, l)
		}
	}
	d.lines = kept
	d.reindex()
	d.normalize()
}

// normalize reecrit l'indentation des idees dont le niveau a ete borne
// (sous-idee devenue orpheline), pour que le fichier dise ce qu'affiche la
// liste. Les lignes deja coherentes ne sont pas touchees.
func (d *Document) normalize() {
	unit := indentWidth(d.unit)
	changed := false
	for _, it := range d.Items {
		m := reTask.FindStringSubmatch(d.lines[it.line])
		if m != nil && indentWidth(m[1]) != it.Level*unit {
			d.lines[it.line] = d.formatLine(it.Level, it.Done, it.Text, it.marker)
			changed = true
		}
	}
	if changed {
		d.reindex()
	}
}

func toggleBox(line string, done bool) string {
	m := reTask.FindStringSubmatchIndex(line)
	if m == nil {
		return line
	}
	box := " "
	if done {
		box = "x"
	}
	// m[6]:m[7] est la case entre crochets.
	return line[:m[6]] + box + line[m[7]:]
}

type snapshot struct {
	lines    []string
	finalEOL bool
}

func (d *Document) snapshot() snapshot {
	return snapshot{lines: append([]string(nil), d.lines...), finalEOL: d.finalEOL}
}

func (d *Document) restore(s snapshot) {
	d.lines, d.finalEOL = s.lines, s.finalEOL
	d.reindex()
}
