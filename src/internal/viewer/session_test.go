package viewer

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"procwatch/internal/config"
)

func call(t *testing.T, s *Session, method string, data any) any {
	t.Helper()
	raw, _ := json.Marshal(data)
	res, err := s.Handle(method, raw)
	if err != nil {
		t.Fatalf("%s : %v", method, err)
	}
	return res
}

func TestSessionJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	_ = os.WriteFile(path, []byte("{\"a\": 1, \"b\": [true, {\"name\": \"x\"}]}\r\n"), 0o644)
	s, err := NewSession(path, config.Default().Viewers)
	if err != nil {
		t.Fatal(err)
	}
	info := call(t, s, "viewer.lire", nil).(map[string]any)
	if info["type"] != "json" || info["fdl"] != "CRLF" || info["detecte"] != true {
		t.Fatalf("lire : %+v", info)
	}

	res := call(t, s, "viewer.json", map[string]any{"texte": `{"a": 1, "b": [true, {"name": "x"}]}`, "lisible": true, "panneau": "tree"}).(map[string]any)
	if res["valide"] != true || res["lisible"] == nil || res["racine"] == nil || res["racineNouvelle"] != true {
		t.Fatalf("json valide : %+v", res)
	}
	// Texte invalide : l'erreur, et l'arborescence de la derniere version
	// valide.
	res = call(t, s, "viewer.json", map[string]any{"texte": `{"a": 1 "b": 2}`, "panneau": "stats"}).(map[string]any)
	if res["valide"] != false || res["erreur"] == nil || res["stats"] == nil {
		t.Fatalf("json invalide : %+v", res)
	}
	kids, _ := json.Marshal(call(t, s, "viewer.jsonEnfants", map[string]any{"indices": []int{1}}))
	if !strings.Contains(string(kids), `"chemin":"$.b[1]"`) {
		t.Errorf("enfants : %s", kids)
	}
	if out := call(t, s, "viewer.jsonTransformer", map[string]any{"texte": `{"b":1,"a":2}`, "operation": "trier", "indent": 2}).(map[string]string); out["texte"] != "{\n  \"a\": 2,\n  \"b\": 1\n}" {
		t.Errorf("trier : %q", out["texte"])
	}
	if _, err := s.Handle("viewer.jsonTransformer", json.RawMessage(`{"texte":"{","operation":"formater"}`)); err == nil {
		t.Error("transformation d'un JSON invalide acceptee")
	}
	if _, err := s.Handle("viewer.inconnue", nil); !errors.Is(err, ErrUnknownMethod) {
		t.Errorf("methode inconnue : %v", err)
	}
}

func TestSessionMarkdownImagesAndLinks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "README.md")
	_ = os.WriteFile(path, []byte("# Titre\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(dir, "img"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "img", "a b.png"), []byte("PNG"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "autre.md"), []byte("x"), 0o644)
	s, err := NewSession(path, config.Default().Viewers)
	if err != nil {
		t.Fatal(err)
	}
	var opened string
	s.OpenLink = func(p string) { opened = p }

	raw, _ := json.Marshal(call(t, s, "viewer.markdown", map[string]string{"texte": "![a](img/a%20b.png) ![b](../secret.txt)"}))
	if !strings.Contains(string(raw), `src=\"/local/img-0.png\"`) {
		t.Fatalf("image locale : %s", raw)
	}
	if data, ok := s.Image("img-0.png"); !ok || string(data) != "PNG" {
		t.Errorf("image servie : %q %v", data, ok)
	}
	if _, ok := s.Image("img-9.png"); ok {
		t.Error("jeton inconnu servi")
	}

	call(t, s, "viewer.lien", map[string]string{"href": "autre.md"})
	if opened != filepath.Join(dir, "autre.md") {
		t.Errorf("lien : %q", opened)
	}
	if _, err := s.Handle("viewer.lien", json.RawMessage(`{"href":"outil.exe"}`)); err == nil {
		t.Error("lien vers un executable suivi")
	}
}

func TestSessionSaveInUTF8(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "notes.txt")
	_ = os.WriteFile(path, []byte{'c', 0xE9, '\r', '\n'}, 0o644)
	s, err := NewSession(path, config.Default().Viewers)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Handle("viewer.enregistrer", json.RawMessage(`{"texte":"cé 😀\n"}`)); err == nil {
		t.Fatal("emoji enregistre en Windows-1252")
	}
	if s.Doc.Text.Encoding != "windows-1252" {
		t.Fatalf("encodage modifie par l'echec : %s", s.Doc.Text.Encoding)
	}
	call(t, s, "viewer.enregistrer", map[string]string{"texte": "cé 😀\n", "encodage": "utf-8"})
	got, _ := os.ReadFile(path)
	if string(got) != "cé 😀\r\n" {
		t.Errorf("enregistre : %q", got)
	}
}
