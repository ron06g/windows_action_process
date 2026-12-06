package idealist

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const sample = "\xEF\xBB\xBF# ProcWatch\r\n" +
	"\r\n" +
	"Notes libres, conservees telles quelles.\r\n" +
	"\r\n" +
	"- [ ] Visionneuse Markdown\r\n" +
	"  - [x] Vue divisee\r\n" +
	"  - [ ] Coloration du code\r\n" +
	"- [ ] Visionneuse JSON\r\n" +
	"  * [X] Arborescence\r\n" +
	"    - [ ] Repli par noeud\r\n" +
	"\r\n" +
	"## Annexe\r\n" +
	"| a | b |\r\n"

func parse(t *testing.T, s string) *Document {
	t.Helper()
	d, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func texts(d *Document) []string {
	var out []string
	for _, it := range d.Items {
		mark := " "
		if it.Done {
			mark = "x"
		}
		out = append(out, strings.Repeat(".", it.Level)+"["+mark+"]"+it.Text)
	}
	return out
}

// Lecture puis ecriture sans modification : fichier identique a l'octet pres.
func TestRoundTripIsLossless(t *testing.T) {
	cases := []string{
		sample,
		"- [ ] a\n- [x] b",                  // sans fin de ligne finale
		"\t- [ ] tab\n\t\t- [ ] tab2\n",     // tabulations
		"texte seul\n\nsans liste\n",        // aucune idee
		"",                                  // fichier vide
		"- [ ]\n    - [ ] quatre espaces\n", // idee vide, retrait de 4
	}
	for _, c := range cases {
		if got := string(parse(t, c).Bytes()); got != c {
			t.Errorf("aller-retour altere :\n%q\n%q", c, got)
		}
	}
}

func TestParse(t *testing.T) {
	d := parse(t, sample)
	if d.Title != "ProcWatch" {
		t.Fatalf("titre = %q", d.Title)
	}
	want := []string{
		"[ ]Visionneuse Markdown", ".[x]Vue divisee", ".[ ]Coloration du code",
		"[ ]Visionneuse JSON", ".[x]Arborescence", "..[ ]Repli par noeud",
	}
	if got := texts(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("idees :\n%q\nattendu\n%q", got, want)
	}
	if done, total := d.Counts(); done != 2 || total != 6 {
		t.Fatalf("compte = %d/%d", done, total)
	}

	// Une sous-idee qui saute un niveau est rattachee a la precedente.
	d = parse(t, "- [ ] a\n      - [ ] trop loin\n")
	if d.Items[1].Level != 1 {
		t.Fatalf("niveau non borne : %d", d.Items[1].Level)
	}
	// Tabulations : un niveau par tabulation.
	d = parse(t, "- [ ] a\n\t- [ ] b\n\t\t- [ ] c\n")
	if d.Items[2].Level != 2 {
		t.Fatalf("niveau avec tabulations : %d", d.Items[2].Level)
	}
}

func TestUTF16Refused(t *testing.T) {
	if _, err := Parse([]byte{0xFF, 0xFE, 'a', 0}); err != ErrUTF16 {
		t.Fatalf("UTF-16 accepte : %v", err)
	}
}

func apply(t *testing.T, d *Document, op Op) Result {
	t.Helper()
	r, err := d.Apply(op)
	if err != nil {
		t.Fatalf("%s : %v", op.Type, err)
	}
	return r
}

func ref(d *Document, i int) *Ref {
	r := d.RefOf(i)
	return &r
}

// Une operation ne touche que les lignes concernees.
func TestCocherIsIdempotentAndLocal(t *testing.T) {
	d := parse(t, sample)
	apply(t, d, Op{Type: "cocher", Cible: ref(d, 2), Fait: true})
	apply(t, d, Op{Type: "cocher", Cible: ref(d, 2), Fait: true})
	want := strings.Replace(sample, "  - [ ] Coloration du code", "  - [x] Coloration du code", 1)
	if got := string(d.Bytes()); got != want {
		t.Fatalf("resultat :\n%q", got)
	}
	// La casse et le marqueur d'origine sont conserves.
	apply(t, d, Op{Type: "cocher", Cible: ref(d, 4), Fait: false})
	if !strings.Contains(string(d.Bytes()), "  * [ ] Arborescence\r\n") {
		t.Fatalf("marqueur perdu :\n%s", d.Bytes())
	}
}

func TestTexte(t *testing.T) {
	d := parse(t, sample)
	apply(t, d, Op{Type: "texte", Cible: ref(d, 3), Texte: "  Visionneuse\r\nJSON  "})
	if d.Items[3].Text != "Visionneuse JSON" {
		t.Fatalf("texte = %q", d.Items[3].Text)
	}
	if _, err := d.Apply(Op{Type: "texte", Cible: ref(d, 3), Texte: "   "}); err != ErrEmptyText {
		t.Fatalf("texte vide accepte : %v", err)
	}
}

func TestInserer(t *testing.T) {
	d := parse(t, sample)
	// A la fin : apres la derniere idee, avant l'annexe.
	apply(t, d, Op{Type: "inserer", Niveau: 0, Idees: []NewItem{{Text: "Raccourcis"}}})
	if !strings.Contains(string(d.Bytes()), "    - [ ] Repli par noeud\r\n- [ ] Raccourcis\r\n\r\n## Annexe") {
		t.Fatalf("insertion en fin :\n%s", d.Bytes())
	}
	// Devant une idee, niveau borne par celle qui precede (au plus +1).
	apply(t, d, Op{Type: "inserer", Avant: ref(d, 3), Niveau: 5, Idees: []NewItem{{Text: "Export HTML"}}})
	if d.Items[3].Text != "Export HTML" || d.Items[3].Level != 2 {
		t.Fatalf("insertion bornee : %+v", d.Items[3])
	}
	if !strings.Contains(string(d.Bytes()), "    - [ ] Export HTML\r\n- [ ] Visionneuse JSON") {
		t.Fatalf("indentation :\n%s", d.Bytes())
	}
}

func TestNewDocumentFirstItem(t *testing.T) {
	d := New("Maison")
	apply(t, d, Op{Type: "inserer", Idees: []NewItem{{Text: "Filtre VMC"}}})
	if got := string(d.Bytes()); got != "# Maison\r\n\r\n- [ ] Filtre VMC\r\n" {
		t.Fatalf("nouveau document : %q", got)
	}
	// Fichier avec un paragraphe et aucune liste : une ligne vide separe.
	d = parse(t, "# T\nUn paragraphe.")
	apply(t, d, Op{Type: "inserer", Idees: []NewItem{{Text: "a"}}})
	if got := string(d.Bytes()); got != "# T\nUn paragraphe.\n\n- [ ] a\n" {
		t.Fatalf("premiere idee : %q", got)
	}
}

func TestSupprimerEtAnnuler(t *testing.T) {
	d := parse(t, sample)
	r := apply(t, d, Op{Type: "supprimer", Cible: ref(d, 3)}) // Visionneuse JSON et ses 2 sous-idees
	if len(r.Removed) != 3 || r.After != nil {
		t.Fatalf("suppression : %+v", r)
	}
	if got := texts(d); len(got) != 3 {
		t.Fatalf("restent : %q", got)
	}
	if !strings.Contains(string(d.Bytes()), "Coloration du code\r\n\r\n## Annexe") {
		t.Fatalf("lignes restantes :\n%s", d.Bytes())
	}

	// Annuler : reinsertion au meme endroit, niveaux relatifs conserves.
	apply(t, d, Op{Type: "inserer", Avant: r.After, Niveau: r.Removed[0].Level, Idees: r.Removed})
	want := []string{
		"[ ]Visionneuse Markdown", ".[x]Vue divisee", ".[ ]Coloration du code",
		"[ ]Visionneuse JSON", ".[x]Arborescence", "..[ ]Repli par noeud",
	}
	if got := texts(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("apres annulation :\n%q", got)
	}
}

func TestDeplacer(t *testing.T) {
	d := parse(t, sample)
	// "Visionneuse JSON" (et ses sous-idees) devant "Visionneuse Markdown".
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 3), Avant: ref(d, 0), Niveau: 0})
	want := []string{
		"[ ]Visionneuse JSON", ".[x]Arborescence", "..[ ]Repli par noeud",
		"[ ]Visionneuse Markdown", ".[x]Vue divisee", ".[ ]Coloration du code",
	}
	if got := texts(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("deplacement :\n%q", got)
	}
	// Le texte libre reste en place.
	if !strings.HasPrefix(string(d.Bytes()), "\xEF\xBB\xBF# ProcWatch\r\n\r\nNotes libres, conservees telles quelles.\r\n\r\n- [ ] Visionneuse JSON\r\n  * [x] Arborescence") {
		t.Fatalf("texte libre deplace :\n%s", d.Bytes())
	}

	// Changement de niveau : "Coloration du code" devient sous-idee de
	// "Vue divisee" ; puis "Visionneuse Markdown" passe sous "Repli" (borne a
	// +1 de l'idee qui precede), ses sous-idees suivent.
	d = parse(t, sample)
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 2), Avant: ref(d, 3), Niveau: 2})
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 0), Niveau: 9})
	want = []string{
		"[ ]Visionneuse JSON", ".[x]Arborescence", "..[ ]Repli par noeud",
		"...[ ]Visionneuse Markdown", "....[x]Vue divisee", ".....[ ]Coloration du code",
	}
	if got := texts(d); !reflect.DeepEqual(got, want) {
		t.Fatalf("niveaux :\n%q", got)
	}

	// Interdit : deplacer une idee dans ses propres sous-idees.
	d = parse(t, sample)
	if _, err := d.Apply(Op{Type: "deplacer", Cible: ref(d, 0), Avant: ref(d, 2), Niveau: 1}); err == nil {
		t.Fatal("deplacement dans ses sous-idees accepte")
	}
	if got := string(d.Bytes()); got != sample {
		t.Fatal("document modifie malgre le refus")
	}
}

// Une sous-idee dont le parent disparait remonte, et le fichier le dit.
func TestOrphanIsRenormalized(t *testing.T) {
	d := parse(t, "- [ ] a\n  - [ ] b\n    - [ ] c\n- [ ] d\n")
	apply(t, d, Op{Type: "deplacer", Cible: ref(d, 1), Avant: ref(d, 3), Niveau: 0}) // b (et c) avant d, au niveau 0
	if got := string(d.Bytes()); got != "- [ ] a\n- [ ] b\n  - [ ] c\n- [ ] d\n" {
		t.Fatalf("renormalisation : %q", got)
	}
}

// Rejeu : la cible est retrouvee par son texte et ses parents quand le
// fichier a change ailleurs.
func TestLocateAfterExternalChange(t *testing.T) {
	d := parse(t, sample)
	target := d.RefOf(5) // "Repli par noeud", sous "Visionneuse JSON" > "Arborescence"

	// Ailleurs, une idee a ete ajoutee en tete : les rangs ont glisse.
	fresh := parse(t, strings.Replace(sample, "- [ ] Visionneuse Markdown", "- [ ] Nouvelle\r\n- [ ] Visionneuse Markdown", 1))
	r := apply(t, fresh, Op{Type: "cocher", Cible: &target, Fait: true})
	if r.Index != 6 || !fresh.Items[6].Done || fresh.Items[6].Text != "Repli par noeud" {
		t.Fatalf("cible mal retrouvee : %+v", r)
	}

	// Meme texte sous deux parents : le chemin departage.
	d = parse(t, "- [ ] A\n  - [ ] x\n- [ ] B\n  - [ ] x\n")
	underB := d.RefOf(3)
	fresh = parse(t, "- [ ] B\n  - [ ] x\n- [ ] A\n  - [ ] x\n")
	r = apply(t, fresh, Op{Type: "cocher", Cible: &underB, Fait: true})
	if r.Index != 1 {
		t.Fatalf("chemin ignore : rang %d", r.Index)
	}

	// Idee supprimee ailleurs : erreur explicite, rien n'est modifie.
	gone := parse(t, "- [ ] A\n")
	if _, err := gone.Apply(Op{Type: "cocher", Cible: &underB, Fait: true}); err != ErrNotFound {
		t.Fatalf("erreur attendue : %v", err)
	}
}

func TestFileReadSaveAndChanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Equipe", "idees.md")

	f, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if DisplayName(f.Doc, path) != "idees" || f.Changed() {
		t.Fatalf("fichier absent mal traite : %q", DisplayName(f.Doc, path))
	}
	if _, err := f.Doc.Apply(Op{Type: "inserer", Idees: []NewItem{{Text: "premiere"}}}); err != nil {
		t.Fatal(err)
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	if f.Changed() {
		t.Fatal("fichier signale modifie juste apres l'ecriture")
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("fichiers residuels (copie de sauvegarde, temporaire) : %v", entries)
	}

	if err := os.WriteFile(path, []byte("# idees\r\n\r\n- [x] premiere\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !f.Changed() {
		t.Fatal("modification exterieure non detectee")
	}
}

func TestSource(t *testing.T) {
	env := map[string]string{"OneDriveCommercial": `C:\Users\a\OneDrive - Entreprise`}
	getenv := func(k string) string { return env[k] }
	cases := map[string]string{
		`C:\Users\a\OneDrive - Entreprise\Equipe\idees.md`: "OneDrive",
		`C:\Users\a\OneDrive\idees.md`:                     "OneDrive",
		`G:\Mon Drive\Notes\maison.md`:                     "Google Drive",
		`G:\Drive partagés\Equipe\idees.md`:                "Google Drive",
		`D:\Projets\ProcWatch\IDEES.md`:                    "Fichier local",
	}
	for p, want := range cases {
		if got := Source(p, getenv); got != want {
			t.Errorf("Source(%q) = %q, attendu %q", p, got, want)
		}
	}
}

func TestConflictCopies(t *testing.T) {
	names := []string{"idees.md", "idees (1).md", "idees-conflict-PC.md", "idees (conflit 2).md",
		"idees-archive.md", "autres.md", "IDEES (2).md"}
	got := ConflictCopies("idees.md", names)
	want := []string{"idees (1).md", "idees-conflict-PC.md", "idees (conflit 2).md", "IDEES (2).md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("copies de conflit : %q", got)
	}
}
