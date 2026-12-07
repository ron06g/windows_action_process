package idealist

import (
	"errors"
	"fmt"
	"strings"
)

// Ref designe une idee : rang attendu, texte, textes de ses parents et titre
// de sa section. Le rang suffit tant que le fichier n'a pas change ; sinon
// l'idee est retrouvee par le reste. C'est ce qui permet de rejouer une
// operation sur une version plus recente du fichier, modifiee ailleurs
// (autre poste, client de synchronisation, editeur de texte).
type Ref struct {
	Index   int      `json:"index"`
	Text    string   `json:"texte"`
	Path    []string `json:"chemin,omitempty"`
	Section string   `json:"section,omitempty"`
}

// SectionRef designe une section : rang attendu et titre. Rang -1 : les
// idees placees avant le premier titre.
type SectionRef struct {
	Index int    `json:"index"`
	Title string `json:"titre"`
}

// NewItem est une idee a inserer.
type NewItem struct {
	Text  string `json:"texte"`
	Level int    `json:"niveau"`
	Done  bool   `json:"fait"`
	Note  string `json:"note,omitempty"`
}

// Op est une modification demandee par la page.
type Op struct {
	// Type vaut cocher, texte, inserer, supprimer, deplacer ou section
	// (nouveau titre, a l'endroit designe comme pour inserer).
	Type string `json:"type"`
	// Cible : l'idee concernee (cocher, texte, supprimer, deplacer).
	Cible *Ref `json:"cible,omitempty"`
	// Avant : inserer ou deplacer devant cette idee.
	Avant *Ref `json:"avant,omitempty"`
	// Section : sans Avant, inserer ou deplacer a la fin de cette section.
	// Debut : au debut de cette section (devant sa premiere idee, ou juste
	// sous son titre si elle n'en a pas). Rien de tout cela : a la fin de la
	// liste.
	Section *SectionRef `json:"section,omitempty"`
	Debut   *SectionRef `json:"debut,omitempty"`
	// NiveauTitre : niveau du titre cree (section), de 2 a 6 ; autre
	// valeur : celui de la section ou il s'insere.
	NiveauTitre int `json:"niveauTitre,omitempty"`
	// Niveau : niveau de la premiere idee inseree ou deplacee.
	Niveau int `json:"niveau"`
	// Fait : etat voulu (cocher). Un etat, pas une bascule : rejouer
	// l'operation donne le meme resultat.
	Fait bool `json:"fait"`
	// Texte : nouveau texte (texte).
	Texte string `json:"texte,omitempty"`
	// Note : nouvelle note (texte) ; absente, la note ne change pas, vide,
	// elle est retiree.
	Note *string `json:"note,omitempty"`
	// NoteAvant : note que la page a montree (texte). Si celle du fichier
	// differe, elle a ete modifiee ailleurs : refus plutot qu'ecrasement.
	NoteAvant *string `json:"noteAvant,omitempty"`
	// Idees : idees a inserer, niveaux relatifs a la premiere (inserer).
	Idees []NewItem `json:"idees,omitempty"`
}

// Result decrit l'effet d'une operation.
type Result struct {
	// Index est le rang de l'idee concernee apres l'operation.
	Index int `json:"index"`
	// Removed, After et Section permettent d'annuler une suppression : les
	// idees retirees (notes comprises), celle qui les suivait dans la meme
	// section, et leur section (pour les remettre a la fin s'il n'y avait
	// rien apres).
	Removed []NewItem   `json:"supprimees,omitempty"`
	After   *Ref        `json:"avant,omitempty"`
	Section *SectionRef `json:"section,omitempty"`
}

var (
	// ErrNotFound : l'idee visee n'existe plus dans le fichier.
	ErrNotFound = errors.New("idée introuvable : la liste a été modifiée entre-temps")
	// ErrSectionNotFound : la section visee n'existe plus dans le fichier.
	ErrSectionNotFound = errors.New("section introuvable : la liste a été modifiée entre-temps")
	// ErrNoteChanged : la note a ete modifiee ailleurs pendant la saisie.
	ErrNoteChanged = errors.New("la note a été modifiée ailleurs entre-temps")
	// ErrEmptyText : une idee doit avoir un texte.
	ErrEmptyText = errors.New("le texte d'une idée ne peut pas être vide")
	// ErrEmptyTitle : une section doit avoir un titre.
	ErrEmptyTitle = errors.New("le titre d'une section ne peut pas être vide")
)

// RefOf rend la reference de l'idee i.
func (d *Document) RefOf(i int) Ref {
	return Ref{Index: i, Text: d.Items[i].Text, Path: d.path(i), Section: d.SectionTitle(d.Items[i].Section)}
}

// SectionRefOf rend la reference de la section s (-1 : avant le premier titre).
func (d *Document) SectionRefOf(s int) SectionRef {
	return SectionRef{Index: s, Title: d.SectionTitle(s)}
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
	if strings.TrimSpace(d.Items[i].Text) != strings.TrimSpace(r.Text) ||
		strings.TrimSpace(d.SectionTitle(d.Items[i].Section)) != strings.TrimSpace(r.Section) {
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
// texte, celui de ses parents et le titre de sa section.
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

// locateSection retrouve une section : a son rang si elle y est encore,
// sinon par son titre.
func (d *Document) locateSection(r SectionRef) (int, error) {
	if r.Index < 0 && strings.TrimSpace(r.Title) == "" {
		return -1, nil
	}
	title := strings.TrimSpace(r.Title)
	if r.Index >= 0 && r.Index < len(d.Sections) && strings.TrimSpace(d.Sections[r.Index].Title) == title {
		return r.Index, nil
	}
	for s := range d.Sections {
		if strings.TrimSpace(d.Sections[s].Title) == title {
			return s, nil
		}
	}
	return -1, ErrSectionNotFound
}

// slot est un endroit ou inserer des idees.
type slot struct {
	at    int  // ligne d'insertion
	prev  int  // niveau de l'idee qui precede dans la meme liste, -1 en tete
	blank bool // ligne vide a placer devant (premiere idee apres du texte)
	after bool // ligne vide a placer apres (texte libre juste dessous)
	eol   bool // fin de fichier : terminer par une fin de ligne
}

// slotBefore : devant l'idee i.
func (d *Document) slotBefore(i int) slot {
	it := d.Items[i]
	prev := -1
	if i > 0 && !it.Start {
		prev = d.Items[i-1].Level
	}
	return slot{at: it.line, prev: prev}
}

// slotEnd : apres la derniere idee et sa note, sinon a la fin du fichier,
// separee d'un paragraphe par une ligne vide.
func (d *Document) slotEnd() slot {
	if n := len(d.Items); n > 0 {
		return slot{at: d.Items[n-1].noteEnd, prev: d.Items[n-1].Level}
	}
	n := len(d.lines)
	return slot{at: n, prev: -1, blank: n > 0 && !blank(d.lines[n-1]), eol: true}
}

// slotEndOfSection : apres la derniere idee de la section s. Section sans
// idee : apres son dernier contenu, avant le titre suivant.
func (d *Document) slotEndOfSection(s int) slot {
	for k := len(d.Items) - 1; k >= 0; k-- {
		if d.Items[k].Section == s {
			return slot{at: d.Items[k].noteEnd, prev: d.Items[k].Level}
		}
	}
	if s < 0 && len(d.Sections) == 0 {
		return d.slotEnd()
	}
	start, end := 0, len(d.lines)
	if s >= 0 {
		start = d.Sections[s].line + 1
		if s+1 < len(d.Sections) {
			end = d.Sections[s+1].line
		}
	} else {
		end = d.Sections[0].line
	}
	k := end
	for k > start && blank(d.lines[k-1]) {
		k--
	}
	_, _, heading := headingText(d.lines[max(k-1, 0)])
	return slot{at: k, prev: -1, blank: k > 0 && !heading && !blank(d.lines[k-1]), eol: k == len(d.lines)}
}

// slotStartOfSection : devant la premiere idee de la section s ; sans idee,
// juste sous son titre et ses lignes de soulignement, avant tout texte (une
// section qui vient d'etre creee a la fin d'une autre a pu recevoir le texte
// libre qui suivait : la premiere idee ne doit pas partir apres lui).
func (d *Document) slotStartOfSection(s int) slot {
	for i, it := range d.Items {
		if it.Section == s {
			return d.slotBefore(i)
		}
	}
	if s < 0 {
		return d.slotEnd()
	}
	at := d.Sections[s].line + 1
	for at < len(d.lines) && reRule.MatchString(d.lines[at]) {
		at++
	}
	_, _, heading := headingText(d.lines[min(at, len(d.lines)-1)])
	after := at < len(d.lines) && !blank(d.lines[at]) && !heading
	return slot{at: at, prev: -1, after: after, eol: at == len(d.lines)}
}

// slotFor rend l'endroit designe par une operation : devant une idee, a la
// fin ou au debut d'une section, ou a la fin de la liste.
func (d *Document) slotFor(avant *Ref, section, debut *SectionRef) (slot, error) {
	switch {
	case avant != nil:
		i, err := d.locate(avant)
		if err != nil {
			return slot{}, err
		}
		return d.slotBefore(i), nil
	case section != nil:
		s, err := d.locateSection(*section)
		if err != nil {
			return slot{}, err
		}
		return d.slotEndOfSection(s), nil
	case debut != nil:
		s, err := d.locateSection(*debut)
		if err != nil {
			return slot{}, err
		}
		return d.slotStartOfSection(s), nil
	}
	return d.slotEnd(), nil
}

// sectionLevelAt rend le niveau de titre d'une section creee a la ligne at :
// celui de la section ou elle s'insere, a defaut de la premiere section, a
// defaut 2 (un titre de niveau 1 deviendrait le nom de l'onglet).
func (d *Document) sectionLevelAt(at int) int {
	for s := len(d.Sections) - 1; s >= 0; s-- {
		if d.Sections[s].line < at {
			return d.Sections[s].Level
		}
	}
	if len(d.Sections) > 0 {
		return d.Sections[0].Level
	}
	return 2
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
		if op.NoteAvant != nil && *op.NoteAvant != it.Note {
			return Result{}, ErrNoteChanged
		}
		d.lines[it.line] = replaceText(d.lines[it.line], text)
		if op.Note != nil && *op.Note != it.Note {
			d.setNote(it, *op.Note)
		}
		d.reindex()
		return Result{Index: i}, nil

	case "inserer":
		if len(op.Idees) == 0 {
			return Result{}, errors.New("aucune idée à insérer")
		}
		blocks := make([]block, len(op.Idees))
		for k, it := range op.Idees {
			it.Text = cleanText(it.Text)
			if it.Text == "" {
				return Result{}, ErrEmptyText
			}
			blocks[k] = block{item: it}
		}
		sl, err := d.slotFor(op.Avant, op.Section, op.Debut)
		if err != nil {
			return Result{}, err
		}
		return Result{Index: d.insert(sl, op.Niveau, blocks)}, nil

	case "supprimer":
		i, err := d.locate(op.Cible)
		if err != nil {
			return Result{}, err
		}
		end := d.subtreeEnd(i)
		sec := d.SectionRefOf(d.Items[i].Section)
		res := Result{Index: i, Section: &sec}
		for _, it := range d.Items[i:end] {
			res.Removed = append(res.Removed, NewItem{Text: it.Text, Level: it.Level, Done: it.Done, Note: it.Note})
		}
		if end < len(d.Items) && d.Items[end].Section == d.Items[i].Section {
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
		moved := make([]block, 0, end-i)
		for _, it := range d.Items[i:end] {
			moved = append(moved, block{
				item:   NewItem{Text: it.Text, Level: it.Level, Done: it.Done},
				marker: it.marker,
				note:   append([]string(nil), d.lines[it.line+1:it.noteEnd]...),
				indent: leadingWidth(d.lines[it.line]),
				raw:    true,
			})
		}
		backup := d.snapshot()
		d.removeItems(i, end)
		sl, err := d.slotFor(op.Avant, op.Section, op.Debut)
		if err != nil {
			d.restore(backup)
			return Result{}, err
		}
		return Result{Index: d.insert(sl, op.Niveau, moved)}, nil

	case "section":
		return d.insertSection(op)
	}
	return Result{}, fmt.Errorf("opération inconnue : « %s »", op.Type)
}

// insertSection ecrit un titre a l'endroit designe ; les idees qui le
// suivent dans la section passent dans la nouvelle. Le resultat donne le
// rang de la section creee.
func (d *Document) insertSection(op Op) (Result, error) {
	title := cleanText(op.Texte)
	if title == "" {
		return Result{}, ErrEmptyTitle
	}
	sl, err := d.slotFor(op.Avant, op.Section, op.Debut)
	if err != nil {
		return Result{}, err
	}
	level := op.NiveauTitre
	if level < 2 || level > 6 {
		level = d.sectionLevelAt(sl.at)
	}
	var lines []string
	if sl.at > 0 && !blank(d.lines[sl.at-1]) {
		lines = append(lines, "")
	}
	heading := sl.at + len(lines)
	lines = append(lines, strings.Repeat("#", level)+" "+title)
	if sl.at == len(d.lines) {
		d.finalEOL = true
	}
	d.lines = append(d.lines[:sl.at], append(lines, d.lines[sl.at:]...)...)
	d.reindex()
	d.normalize()
	for s := range d.Sections {
		if d.Sections[s].line == heading {
			return Result{Index: s}, nil
		}
	}
	return Result{Index: -1}, nil
}

// block est une idee a ecrire, avec sa note.
type block struct {
	item   NewItem
	marker string   // vide : celui du document
	note   []string // lignes d'origine de la note (raw)
	indent int      // retrait d'origine de l'idee (raw)
	raw    bool     // note d'origine, decalee avec l'idee ; sinon formee depuis item.Note
}

// insert ecrit des idees a l'endroit sl et rend le rang de la premiere. Le
// niveau de la premiere est borne par celui de l'idee qui precede (au plus
// un cran de plus) ; les suivantes gardent leur ecart relatif, borne de la
// meme facon. Chaque note suit son idee.
func (d *Document) insert(sl slot, level int, blocks []block) int {
	prev := sl.prev
	first := blocks[0].item.Level

	var lines []string
	if sl.blank {
		lines = append(lines, "")
	}
	for k, b := range blocks {
		lv := level + (b.item.Level - first)
		if k == 0 {
			lv = level
		}
		lv = max(0, min(lv, prev+1))
		prev = lv
		marker := d.defaultMarker()
		if b.marker != "" {
			marker = b.marker
		}
		line := d.formatLine(lv, b.item.Done, b.item.Text, marker)
		lines = append(lines, line)
		w := leadingWidth(line)
		if b.raw {
			for _, n := range b.note {
				lines = append(lines, d.shift(n, w-b.indent))
			}
		} else if b.item.Note != "" {
			lines = append(lines, d.noteLines(b.item.Note, w)...)
		}
	}

	if sl.after {
		lines = append(lines, "")
	}
	at := sl.at
	d.lines = append(d.lines[:at], append(lines, d.lines[at:]...)...)
	if sl.eol {
		d.finalEOL = true
	}
	if sl.blank {
		at++
	}
	d.reindex()
	d.normalize()
	idx := 0
	for idx < len(d.Items) && d.Items[idx].line < at {
		idx++
	}
	return idx
}

// removeItems retire les lignes des idees [i, end) et de leurs notes.
func (d *Document) removeItems(i, end int) {
	drop := map[int]bool{}
	for _, it := range d.Items[i:end] {
		for k := it.line; k < it.noteEnd; k++ {
			drop[k] = true
		}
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

// setNote remplace la note d'une idee. Une note existante garde son retrait ;
// une nouvelle note s'aligne apres "- [ ] ".
func (d *Document) setNote(it Item, note string) {
	w := leadingWidth(d.lines[it.line])
	lines := d.noteLines(note, w)
	if it.noteEnd > it.line+1 {
		// Retrait de la note actuelle : celui de sa ligne la moins en retrait.
		common := -1
		for _, l := range d.lines[it.line+1 : it.noteEnd] {
			if !blank(l) && (common < 0 || leadingWidth(l) < common) {
				common = leadingWidth(l)
			}
		}
		for k := range lines {
			lines[k] = d.shift(lines[k], common-(w+6))
		}
	}
	rest := append(lines, d.lines[it.noteEnd:]...)
	d.lines = append(d.lines[:it.line+1], rest...)
}

// normalize reecrit l'indentation des idees dont le niveau a ete borne
// (sous-idee devenue orpheline), pour que le fichier dise ce qu'affiche la
// liste. Leur note est decalee d'autant. Les lignes deja coherentes ne sont
// pas touchees.
func (d *Document) normalize() {
	unit := indentWidth(d.unit)
	changed := false
	for _, it := range d.Items {
		m := reTask.FindStringSubmatch(d.lines[it.line])
		if m == nil {
			continue
		}
		if old := indentWidth(m[1]); old != it.Level*unit {
			d.lines[it.line] = d.formatLine(it.Level, it.Done, it.Text, it.marker)
			delta := leadingWidth(d.lines[it.line]) - old
			for k := it.line + 1; k < it.noteEnd; k++ {
				d.lines[k] = d.shift(d.lines[k], delta)
			}
			changed = true
		}
	}
	if changed {
		d.reindex()
	}
}

// replaceText remplace le texte d'une ligne d'idee sans toucher a son
// retrait, a son marqueur ni a sa case.
func replaceText(line, text string) string {
	m := reTask.FindStringSubmatchIndex(line)
	if m == nil {
		return line
	}
	// m[6]:m[7] est la case entre crochets ; m[8]:m[9] le texte.
	if m[8] >= 0 {
		return line[:m[8]] + text
	}
	return line[:m[7]+1] + " " + text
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
