package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Un journal desactive ne cree aucun fichier ; le reactiver a chaud le cree a
// la premiere ecriture.
func TestOffCreatesNoFileUntilEnabled(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sous-dossier", "ProcWatch.log")
	h := Setup(Options{Path: path, Level: "off"})
	defer h.Close()

	h.Logger.Error("ne doit pas etre ecrit")
	h.Logger.Info("ne doit pas etre ecrit non plus")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("fichier cree alors que le journal est desactive : %v", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("dossier cree alors que le journal est desactive")
	}

	h.SetLevel("info")
	h.Logger.Debug("filtre")
	h.Logger.Info("premier message")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("journal non cree apres reactivation : %v", err)
	}
	if !strings.Contains(string(data), "premier message") || strings.Contains(string(data), "filtre") {
		t.Fatalf("contenu inattendu : %q", data)
	}
}

func TestParseLevel(t *testing.T) {
	if ParseLevel("OFF") != LevelOff || ParseLevel(" warning ") != ParseLevel("warn") {
		t.Fatal("niveaux mal reconnus")
	}
	if ParseLevel("off") <= ParseLevel("error") {
		t.Fatal("off doit etre au-dessus de error")
	}
}
