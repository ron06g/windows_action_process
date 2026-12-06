package viewer

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"procwatch/internal/textview"
)

func TestKindOf(t *testing.T) {
	for path, want := range map[string]Kind{
		`C:\a\README.md`: Markdown, "x.MARKDOWN": Markdown, "config.json": JSON,
		"notes.txt": Text, "ProcWatch.log": Text, "demo.nfo": NFO, "file_id.diz": NFO,
	} {
		if k, ok := KindOf(path); !ok || k != want {
			t.Errorf("%s : %s %v", path, k, ok)
		}
	}
	if _, ok := KindOf("programme.exe"); ok {
		t.Error(".exe accepte")
	}
}

func TestOpenSaveKeepsFormat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	orig := []byte{'C', 0xE9, 'l', 0xE8, 'b', 'r', 'e', '\r', '\n', 'b', '\r', '\n'}
	if err := os.WriteFile(path, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path, textview.Auto)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != Text || d.Text.Encoding != textview.Windows1252 || d.Text.Content != "Célèbre\nb\n" {
		t.Fatalf("ouverture : %+v", d.Text)
	}
	if err := d.Save("Célèbre\nb modifié\n", false); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	want := []byte{'C', 0xE9, 'l', 0xE8, 'b', 'r', 'e', '\r', '\n', 'b', ' ', 'm', 'o', 'd', 'i', 'f', 'i', 0xE9, '\r', '\n'}
	if !bytes.Equal(got, want) {
		t.Errorf("enregistre : %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Errorf("fichiers laisses dans le dossier : %d", len(entries))
	}
	if d.Changed() {
		t.Error("changement signale apres notre propre enregistrement")
	}

	// Caractere absent de Windows-1252 : rien n'est ecrit.
	var u *textview.UnsupportedError
	if err := d.Save("emoji 😀", false); !errors.As(err, &u) {
		t.Errorf("erreur attendue : %v", err)
	}
	if again, _ := os.ReadFile(path); !bytes.Equal(again, want) {
		t.Error("fichier modifie malgre l'erreur")
	}
}

func TestChangedOnDisk(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.json")
	if err := os.WriteFile(path, []byte(`{"a":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Open(path, textview.Auto)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(2 * time.Second)
	if err := os.WriteFile(path, []byte(`{"a":2}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(path, later, later)
	if !d.Changed() {
		t.Fatal("changement non detecte")
	}
	if err := d.Save(`{"a":3}`, false); !errors.Is(err, ErrChangedOnDisk) {
		t.Fatalf("ecrasement silencieux : %v", err)
	}
	if err := d.Reload(); err != nil || d.Text.Content != `{"a":2}` || d.Changed() {
		t.Fatalf("rechargement : %v %q", err, d.Text.Content)
	}
	if err := d.Save(`{"a":3}`, false); err != nil {
		t.Fatal(err)
	}
}

func TestOpenRefusals(t *testing.T) {
	dir := t.TempDir()
	if _, err := Open(filepath.Join(dir, "x.exe"), textview.Auto); !errors.Is(err, ErrUnsupported) {
		t.Errorf("type : %v", err)
	}
	if _, err := Open(filepath.Join(dir, "absent.md"), textview.Auto); err == nil {
		t.Error("fichier absent accepte")
	}
	big := filepath.Join(dir, "gros.txt")
	f, _ := os.Create(big)
	_ = f.Truncate(MaxSize + 1)
	_ = f.Close()
	if _, err := Open(big, textview.Auto); err == nil || !strings.Contains(err.Error(), "trop volumineux") {
		t.Errorf("taille : %v", err)
	}
}

func TestLinksAndImages(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "README.md")
	other := filepath.Join(dir, "docs", "guide d'usage.md")
	_ = os.MkdirAll(filepath.Dir(other), 0o755)
	_ = os.WriteFile(other, []byte("# Guide"), 0o644)

	if p, err := LinkPath(doc, "docs/guide%20d'usage.md#section"); err != nil || p != other {
		t.Errorf("lien : %q %v", p, err)
	}
	for _, bad := range []string{"https://exemple.fr", "C:/Windows/notepad.exe", "outil.exe", "docs/absent.md", "#ancre"} {
		if _, err := LinkPath(doc, bad); err == nil {
			t.Errorf("lien %q suivi", bad)
		}
	}
	if p, ok := ImagePath(doc, "img/capture.PNG"); !ok || p != filepath.Join(dir, "img", "capture.PNG") {
		t.Errorf("image : %q %v", p, ok)
	}
	for _, bad := range []string{"secret.txt", "http://x/y.png", "C:/x.png"} {
		if _, ok := ImagePath(doc, bad); ok {
			t.Errorf("image %q acceptee", bad)
		}
	}
	if Size(1184) != "1,2 Ko" || Size(512) != "512 octets" || Size(3<<20) != "3,0 Mo" {
		t.Errorf("tailles : %s %s %s", Size(1184), Size(512), Size(3<<20))
	}
}
