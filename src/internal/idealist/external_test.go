package idealist

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestExternalWatch(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.md")
	b := filepath.Join(dir, "b.md")
	stamp := time.Now().Add(-time.Hour)
	write := func(p, s string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		// Date distincte a chaque ecriture : certains systemes de fichiers
		// ont une resolution grossiere.
		stamp = stamp.Add(time.Minute)
		if err := os.Chtimes(p, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	check := func(w *ExternalWatch, want ...string) {
		t.Helper()
		got := w.Check()
		if len(got) == 0 && len(want) == 0 {
			return
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("modifies : %q, attendu %q", got, want)
		}
	}

	write(a, "- [ ] un\n")
	w := NewExternalWatch()
	w.Track([]string{a, b})
	check(w) // premiere verification : etat de reference, rien a signaler

	// Modification exterieure : signalee une fois.
	write(a, "- [ ] un\n- [ ] deux\n")
	check(w, a)
	check(w)

	// Ecriture annoncee par IdeaList : jamais signalee.
	w.Expect(a, []byte("- [x] un\n"))
	write(a, "- [x] un\n")
	check(w)

	// Date changee, contenu identique : rien.
	write(a, "- [x] un\n")
	check(w)

	// Fichier absent puis cree ailleurs : signale ; supprime : non.
	write(b, "- [ ] b\n")
	check(w, b)
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	check(w)

	// Fichier qui n'est plus suivi : oublie.
	w.Track([]string{b})
	write(a, "autre chose\n")
	check(w)
}
