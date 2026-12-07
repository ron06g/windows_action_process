package idealist

import (
	"reflect"
	"strings"
	"testing"
)

// Document a la maniere d'un fichier de travail : titre, texte libre,
// sections soulignees par decoration, notes sous les idees, idees a la
// marge, partie finale sans puces.
const doc = "# Projet\n" +
	"----------\n" +
	"\n" +
	"Taches et idees\n" +
	"\n" +
	"## Serveur :\n" +
	"-----------\n" +
	"- [ ] Securiser\n" +
	"    - [ ] tester\n" +
	"    - [x] separer\n" +
	"\n" +
	"- [ ] basculer de domaine\n" +
	"      Prevoir un generateur\n" +
	"      Doit creer une instance\n" +
	"\n" +
	"- [x] Page d'atterrissage\n" +
	"      Utilisation de x-safari.\n" +
	"      - navigateur integre : redirection ;\n" +
	"\n" +
	"          - detail en retrait\n" +
	"      Fait : sortie avant la connexion\n" +
	"        \n" +
	"## Bornes :\n" +
	"- [x] Messages\n" +
	"\n" +
	"## Vide :\n" +
	"Rien a faire.\n" +
	"\n" +
	"## Parent :\n" +
	"### Enfant :\n" +
	"- [ ] sous-section\n" +
	"\n" +
	"Partie libre :\n" +
	"[ ] [HAUTE] - pas une idee (sans puce)\n" +
	"      [ ] [MANUEL] - pas une idee non plus\n"

type view struct {
	Text    string
	Level   int
	Section string
	Note    string
}

func views(d *Document) []view {
	var out []view
	for _, it := range d.Items {
		out = append(out, view{it.Text, it.Level, d.SectionTitle(it.Section), it.Note})
	}
	return out
}

func TestSectionsNotesAndTitle(t *testing.T) {
	d := parse(t, doc)
	if string(d.Bytes()) != doc {
		t.Fatal("aller-retour altere")
	}
	if d.Title != "Projet" {
		t.Fatalf("titre = %q", d.Title)
	}
	want := []view{
		{"Securiser", 0, "Serveur :", ""},
		{"tester", 1, "Serveur :", ""},
		{"separer", 1, "Serveur :", ""},
		{"basculer de domaine", 0, "Serveur :", "Prevoir un generateur\nDoit creer une instance"},
		{"Page d'atterrissage", 0, "Serveur :", "Utilisation de x-safari.\n- navigateur integre : redirection ;\n\n    - detail en retrait\nFait : sortie avant la connexion"},
		{"Messages", 0, "Bornes :", ""},
		{"sous-section", 0, "Enfant :", ""},
	}
	if got := views(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("idees :\n%+v\nattendu\n%+v", got, want)
	}
	type sec struct {
		Title        string
		Level, Ideas int
		Shown        bool
	}
	var secs []sec
	for _, s := range d.Sections {
		secs = append(secs, sec{s.Title, s.Level, s.Ideas, s.Shown})
	}
	wantSecs := []sec{
		{"Serveur :", 2, 5, true}, {"Bornes :", 2, 1, true}, {"Vide :", 2, 0, false},
		{"Parent :", 2, 0, true}, {"Enfant :", 3, 1, true},
	}
	if !reflect.DeepEqual(secs, wantSecs) {
		t.Fatalf("sections :\n%+v", secs)
	}
}

func TestTitleRule(t *testing.T) {
	// Deux titres de niveau 1 : ce sont des sections, l'onglet prend le nom
	// du fichier.
	d := parse(t, "# Courses\n- [ ] pain\n# Bricolage\n- [ ] vis\n")
	if d.Title != "" || len(d.Sections) != 2 || d.Items[1].Section != 1 {
		t.Fatalf("deux titres : %q %+v", d.Title, d.Sections)
	}
	// Un seul titre de niveau 1, apres la premiere idee : une section.
	d = parse(t, "- [ ] a\n# Fin\n- [ ] b\n")
	if d.Title != "" || len(d.Sections) != 1 || d.Items[0].Section != -1 {
		t.Fatalf("titre apres une idee : %q %+v", d.Title, d.Sections)
	}
	// Sequence de fermeture et titre vide.
	d = parse(t, "## Titre ##\n- [ ] a\n##\n- [ ] b\n#hashtag\n")
	if d.Sections[0].Title != "Titre" || d.Sections[1].Title != "" || len(d.Sections) != 2 {
		t.Fatalf("titres : %+v", d.Sections)
	}
}

// Un titre ou une ligne a la marge ferme la liste ; une ligne en retrait
// sous une idee est sa note.
func TestHierarchyBreaks(t *testing.T) {
	cases := map[string][]int{
		"- [ ] a\n## S\n    - [ ] b\n":              {0, 0},
		"- [ ] a\ntexte\n  - [ ] b\n":               {0, 0},
		"- [ ] a\n  note\n  - [ ] b\n":              {0, 1},
		"- [ ] a\n\n  - [ ] b\n\n    - [ ] c\n":     {0, 1, 2},
		"- [ ] a\n---\n- [ ] b\n    - [ ] c\n":      {0, 0, 1},
		"## S\n    - [ ] a\n    - [ ] b\n":          {0, 1},
		"- [ ] a\n  - [ ] b\n# T\n- [ ] c\n# U\n":   {0, 1, 0},
		"- [ ] a\n      note\n- [ ] b\n  - [ ] c\n": {0, 0, 1},
	}
	for src, want := range cases {
		d := parse(t, src)
		var got []int
		for _, it := range d.Items {
			got = append(got, it.Level)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%q : niveaux %v, attendu %v", src, got, want)
		}
	}
	d := parse(t, "- [ ] a\n  note\n  - [ ] b\n")
	if d.Items[0].Note != "note" {
		t.Fatalf("note = %q", d.Items[0].Note)
	}
}

func TestCodeBlocksIgnored(t *testing.T) {
	src := "- [ ] vraie\n\n```markdown\n# pas un titre\n- [ ] fausse\n```\n\n~~~~\n- [ ] fausse\n```\n- [ ] toujours dans le bloc\n~~~~\n- [ ] apres\n"
	d := parse(t, src)
	if got := texts(d); !reflect.DeepEqual(got, []string{"[ ]vraie", "[ ]apres"}) || len(d.Sections) != 0 {
		t.Fatalf("blocs de code : %q %+v", got, d.Sections)
	}
	if string(d.Bytes()) != src {
		t.Fatal("aller-retour altere")
	}
}

func TestNoteFollowsItsIdea(t *testing.T) {
	src := "## A\n- [ ] un\n      note de un\n        detail\n- [ ] deux\n\n## B\n- [ ] trois\n"

	// Suppression : la note part avec l'idee, l'annulation la remet.
	d := parse(t, src)
	r := apply(t, d, Op{Type: "supprimer", Cible: ref(d, 0)})
	if got := string(d.Bytes()); got != "## A\n- [ ] deux\n\n## B\n- [ ] trois\n" {
		t.Fatalf("suppression : %q", got)
	}
	if r.Removed[0].Note != "note de un\n  detail" || r.After.Text != "deux" {
		t.Fatalf("resultat : %+v", r)
	}
	apply(t, d, Op{Type: "inserer", Avant: r.After, Section: r.Section, Niveau: 0, Idees: r.Removed})
	if got := string(d.Bytes()); got != src {
		t.Fatalf("annulation : %q", got)
	}

	// Deplacement en sous-idee : la note suit, decalee d'autant.
	d = parse(t, src)
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 0), Avant: ref(d, 2), Niveau: 0})
	want := "## A\n- [ ] deux\n\n## B\n- [ ] un\n      note de un\n        detail\n- [ ] trois\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("deplacement : %q", got)
	}
	b := d.SectionRefOf(1)
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 1), Section: &b, Niveau: 1})
	want = "## A\n- [ ] deux\n\n## B\n- [ ] trois\n  - [ ] un\n        note de un\n          detail\n"
	if got := string(d.Bytes()); got != want {
		t.Fatalf("deplacement en sous-idee : %q", got)
	}
	// Devant la premiere idee d'une section, une sous-idee est impossible :
	// niveau ramene a 0.
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 2), Avant: ref(d, 1), Niveau: 1})
	if d.Items[1].Text != "un" || d.Items[1].Level != 0 {
		t.Fatalf("niveau en tete de section : %+v", d.Items[1])
	}

	// Insertion a la fin : apres la note de la derniere idee, pas entre les
	// deux.
	d = parse(t, "- [ ] a\n      note\n")
	apply(t, d, Op{Type: "inserer", Niveau: 0, Idees: []NewItem{{Text: "b"}}})
	if got := string(d.Bytes()); got != "- [ ] a\n      note\n- [ ] b\n" {
		t.Fatalf("insertion en fin : %q", got)
	}
}

func TestEditNote(t *testing.T) {
	src := "- [ ] a\n- [ ] b\n    ancienne note\n- [ ] c\n"
	note := func(s string) *string { return &s }

	// Nouvelle note : alignee apres "- [ ] ", lignes vides de bord retirees,
	// lignes vides internes et retraits internes gardes.
	d := parse(t, src)
	apply(t, d, Op{Type: "texte", Cible: ref(d, 0), Texte: "a", Note: note("\n premiere\n\n   seconde\n\n"), NoteAvant: note("")})
	if got := string(d.Bytes()); got != "- [ ] a\n      premiere\n\n        seconde\n- [ ] b\n    ancienne note\n- [ ] c\n" {
		t.Fatalf("nouvelle note : %q", got)
	}
	if d.Items[0].Note != "premiere\n\n  seconde" {
		t.Fatalf("note relue : %q", d.Items[0].Note)
	}

	// Note existante : son retrait est garde.
	d = parse(t, src)
	apply(t, d, Op{Type: "texte", Cible: ref(d, 1), Texte: "b", Note: note("une\nautre")})
	if got := string(d.Bytes()); got != "- [ ] a\n- [ ] b\n    une\n    autre\n- [ ] c\n" {
		t.Fatalf("note remplacee : %q", got)
	}

	// Note videe : lignes retirees. Texte change sans note : note intacte.
	d = parse(t, src)
	apply(t, d, Op{Type: "texte", Cible: ref(d, 1), Texte: "B", Note: note("  ")})
	apply(t, d, Op{Type: "texte", Cible: ref(d, 0), Texte: "A"})
	if got := string(d.Bytes()); got != "- [ ] A\n- [ ] B\n- [ ] c\n" {
		t.Fatalf("note retiree : %q", got)
	}

	// Note modifiee ailleurs : refus, rien n'est ecrit.
	d = parse(t, src)
	if _, err := d.Apply(Op{Type: "texte", Cible: ref(d, 1), Texte: "b", Note: note("x"), NoteAvant: note("vieille")}); err != ErrNoteChanged {
		t.Fatalf("conflit non detecte : %v", err)
	}
	if string(d.Bytes()) != src {
		t.Fatal("document modifie malgre le refus")
	}

	// Le retrait de l'idee est garde quand son texte change.
	d = parse(t, "## S\n   - [ ] decalee  \n")
	apply(t, d, Op{Type: "texte", Cible: ref(d, 0), Texte: "nouveau"})
	if got := string(d.Bytes()); got != "## S\n   - [ ] nouveau\n" {
		t.Fatalf("retrait perdu : %q", got)
	}
	d = parse(t, "* [x]\n")
	apply(t, d, Op{Type: "texte", Cible: ref(d, 0), Texte: "vide"})
	if got := string(d.Bytes()); got != "* [x] vide\n" {
		t.Fatalf("idee sans texte : %q", got)
	}
}

func TestEndOfSection(t *testing.T) {
	src := "# T\n\n## A\n- [ ] a1\n  - [ ] a2\n\n## Vide\nUn paragraphe.\n\n## B\n- [ ] b1\n"
	sec := func(d *Document, title string) *SectionRef {
		for s := range d.Sections {
			if d.Sections[s].Title == title {
				r := d.SectionRefOf(s)
				return &r
			}
		}
		t.Fatalf("section %q absente", title)
		return nil
	}

	// Fin d'une section : apres sa derniere idee, niveau borne par elle.
	d := parse(t, src)
	r := apply(t, d, Op{Type: "inserer", Section: sec(d, "A"), Niveau: 5, Idees: []NewItem{{Text: "a3"}}})
	if d.Items[r.Index].Text != "a3" || d.Items[r.Index].Level != 2 || d.SectionTitle(d.Items[r.Index].Section) != "A" {
		t.Fatalf("fin de section : %+v", d.Items[r.Index])
	}

	// Section sans idee : apres son paragraphe, une ligne vide entre deux.
	d = parse(t, src)
	apply(t, d, Op{Type: "inserer", Section: sec(d, "Vide"), Idees: []NewItem{{Text: "v1"}}})
	if !strings.Contains(string(d.Bytes()), "## Vide\nUn paragraphe.\n\n- [ ] v1\n\n## B") {
		t.Fatalf("section vide :\n%s", d.Bytes())
	}

	// Devant la premiere idee d'une section : debut de liste, niveau 0.
	d = parse(t, src)
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 1), Avant: ref(d, 2), Niveau: 3})
	if got := texts(d); !reflect.DeepEqual(got, []string{"[ ]a1", "[ ]a2", "[ ]b1"}) || d.SectionTitle(d.Items[1].Section) != "B" {
		t.Fatalf("debut de section : %q", got)
	}

	// Supprimer la derniere idee d'une section puis annuler : elle revient
	// dans sa section, pas sous le titre suivant.
	d = parse(t, src)
	res := apply(t, d, Op{Type: "supprimer", Cible: ref(d, 0)})
	if res.After != nil || res.Section.Title != "A" {
		t.Fatalf("suppression : %+v", res)
	}
	apply(t, d, Op{Type: "inserer", Avant: res.After, Section: res.Section, Niveau: 0, Idees: res.Removed})
	if got := string(d.Bytes()); got != src {
		t.Fatalf("annulation :\n%q\n%q", got, src)
	}

	// Section disparue : erreur explicite.
	d = parse(t, src)
	if _, err := d.Apply(Op{Type: "inserer", Section: &SectionRef{Index: 7, Title: "Z"}, Idees: []NewItem{{Text: "z"}}}); err != ErrSectionNotFound {
		t.Fatalf("section absente : %v", err)
	}
}

// Une section vide (rien, ou un soulignement) s'affiche ; une section de
// texte sans idee, non ; un parent l'est par ses sous-sections.
func TestEmptySectionsShown(t *testing.T) {
	d := parse(t, "# T\n## Vide\n-----\n\n## Texte\nUn paragraphe.\n## Parent\n### Fille\ntexte\n## Fin\n")
	got := map[string]bool{}
	for _, s := range d.Sections {
		got[s.Title] = s.Shown
	}
	want := map[string]bool{"Vide": true, "Texte": false, "Parent": false, "Fille": false, "Fin": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sections affichees : %v", got)
	}
}

func TestInsertSection(t *testing.T) {
	src := "# Projet\n\n## A\n- [ ] a1\n    - [ ] a1.1\n- [ ] a2\n\n## B\n- [ ] b1\n\nTexte libre final.\n"

	// Entre deux idees : le titre prend le niveau de la section, les idees
	// qui suivent passent dans la nouvelle.
	d := parse(t, src)
	r := apply(t, d, Op{Type: "section", Avant: ref(d, 2), Texte: "  Nouvelle  "})
	if got := string(d.Bytes()); got != "# Projet\n\n## A\n- [ ] a1\n    - [ ] a1.1\n\n## Nouvelle\n- [ ] a2\n\n## B\n- [ ] b1\n\nTexte libre final.\n" {
		t.Fatalf("entre deux idees : %q", got)
	}
	if d.Sections[r.Index].Title != "Nouvelle" || d.SectionTitle(d.Items[2].Section) != "Nouvelle" || d.Title != "Projet" {
		t.Fatalf("section : %+v", d.Sections)
	}

	// Entre un parent et sa sous-idee : la sous-idee ouvre la nouvelle liste,
	// au niveau 0, et le fichier le dit.
	d = parse(t, src)
	apply(t, d, Op{Type: "section", Avant: ref(d, 1), Texte: "Coupure", NiveauTitre: 3})
	if !strings.Contains(string(d.Bytes()), "- [ ] a1\n\n### Coupure\n- [ ] a1.1\n- [ ] a2\n") || d.Items[1].Level != 0 {
		t.Fatalf("coupure d'une sous-liste :\n%s", d.Bytes())
	}

	// A la fin de la derniere section : le texte libre qui suivait passe
	// sous le nouveau titre ; la section est cachee (du texte, pas d'idee),
	// mais sa premiere idee se place juste sous le titre, pas apres le texte.
	d = parse(t, src)
	b := d.SectionRefOf(1)
	r = apply(t, d, Op{Type: "section", Section: &b, Texte: "Suite"})
	if d.Sections[r.Index].Shown {
		t.Fatal("section de texte sans idee affichee")
	}
	nouvelle := d.SectionRefOf(r.Index)
	apply(t, d, Op{Type: "inserer", Debut: &nouvelle, Idees: []NewItem{{Text: "premiere"}}})
	if !strings.HasSuffix(string(d.Bytes()), "- [ ] b1\n\n## Suite\n- [ ] premiere\n\nTexte libre final.\n") {
		t.Fatalf("premiere idee de la section :\n%s", d.Bytes())
	}

	// Sans section dans le fichier : niveau 2 (un niveau 1 nommerait
	// l'onglet). Titre vide refuse.
	d = parse(t, "# Courses\n- [ ] pain\n- [ ] vis\n")
	apply(t, d, Op{Type: "section", Avant: ref(d, 1), Texte: "Bricolage"})
	if got := string(d.Bytes()); got != "# Courses\n- [ ] pain\n\n## Bricolage\n- [ ] vis\n" || d.Title != "Courses" {
		t.Fatalf("premiere section : %q", got)
	}
	if _, err := d.Apply(Op{Type: "section", Texte: " \t "}); err != ErrEmptyTitle {
		t.Fatalf("titre vide : %v", err)
	}

	// En fin de fichier sans fin de ligne finale : section puis idee.
	d = parse(t, "## A\n- [ ] a")
	r = apply(t, d, Op{Type: "section", Texte: "B"})
	sec := d.SectionRefOf(r.Index)
	apply(t, d, Op{Type: "inserer", Debut: &sec, Idees: []NewItem{{Text: "b"}}})
	if got := string(d.Bytes()); got != "## A\n- [ ] a\n\n## B\n- [ ] b\n" || !d.Sections[1].Shown {
		t.Fatalf("fin de fichier : %q", got)
	}
}

// Debut d'une section : devant sa premiere idee, apres son texte
// d'introduction ; sans idee, sous le titre et son soulignement.
func TestStartOfSection(t *testing.T) {
	d := parse(t, "## S\nIntro.\n\n- [ ] a\n## T\n-----\nTexte.\n")
	s, tt := d.SectionRefOf(0), d.SectionRefOf(1)
	apply(t, d, Op{Type: "inserer", Debut: &s, Idees: []NewItem{{Text: "premiere"}}})
	apply(t, d, Op{Type: "inserer", Debut: &tt, Idees: []NewItem{{Text: "t1"}}})
	if got := string(d.Bytes()); got != "## S\nIntro.\n\n- [ ] premiere\n- [ ] a\n## T\n-----\n- [ ] t1\n\nTexte.\n" {
		t.Fatalf("debut de section : %q", got)
	}
}

// Rejeu : deux idees de meme texte et memes parents, dans deux sections.
func TestLocateBySection(t *testing.T) {
	d := parse(t, "## A\n- [ ] x\n## B\n- [ ] x\n")
	inB := d.RefOf(1)
	fresh := parse(t, "## B\n- [ ] x\n## A\n- [ ] x\n")
	r := apply(t, fresh, Op{Type: "cocher", Cible: &inB, Fait: true})
	if r.Index != 0 || fresh.SectionTitle(fresh.Items[0].Section) != "B" {
		t.Fatalf("section ignoree : rang %d", r.Index)
	}
}
