package webui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFit(t *testing.T) {
	work := Rect{0, 0, 1920, 1040}
	cases := []struct {
		name string
		in   Placement
		want Placement
		ok   bool
	}{
		{"deja dedans", Placement{100, 100, 1280, 880, true}, Placement{100, 100, 1280, 880, true}, true},
		{"deborde a droite", Placement{1500, 100, 2680, 880, false}, Placement{740, 100, 1920, 880, false}, true},
		{"deborde en haut", Placement{100, -50, 1280, 730, false}, Placement{100, 0, 1280, 780, false}, true},
		{"plus grand que l'ecran", Placement{-10, -10, 2500, 1500, false}, Placement{0, 0, 1920, 1040, false}, true},
		{"ecran debranche", Placement{2000, 100, 3180, 880, false}, Placement{}, false},
		{"vide", Placement{}, Placement{}, false},
	}
	for _, c := range cases {
		got, ok := Fit(c.in, work)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s : %+v %v, attendu %+v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestCascade(t *testing.T) {
	work := Rect{0, 0, 1920, 1040}
	p := Placement{Left: 100, Top: 100, Right: 1280, Bottom: 880}

	// Aucune fenetre a cette place : inchange.
	if got := Cascade(p, []Rect{{500, 500, 900, 900}}, 30, work); got != p {
		t.Fatalf("decale sans raison : %+v", got)
	}
	// Deux fenetres deja empilees : troisieme place.
	open := []Rect{{100, 100, 1280, 880}, {131, 129, 1311, 909}}
	if got := Cascade(p, open, 30, work); got.Left != 160 || got.Top != 160 || got.Right-got.Left != 1180 {
		t.Fatalf("cascade : %+v", got)
	}
	// Sortirait de l'ecran : repart du coin de la zone de travail.
	q := Placement{Left: 740, Top: 260, Right: 1920, Bottom: 1040}
	if got := Cascade(q, []Rect{{740, 260, 1920, 1040}}, 30, work); got.Left != 0 || got.Top != 0 {
		t.Fatalf("retour au coin : %+v", got)
	}
}

func TestPlacementStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sous-dossier", "etat_fenetres.json")
	s := NewPlacementStore(path)
	if _, ok := s.Get("visionneuses"); ok {
		t.Fatal("placement sans fichier")
	}
	p := Placement{10, 20, 1190, 800, true}
	if err := s.Set("visionneuses", p); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("autre", Placement{1, 2, 3, 4, false}); err != nil {
		t.Fatal(err)
	}
	if got, ok := NewPlacementStore(path).Get("visionneuses"); !ok || got != p {
		t.Fatalf("relu : %+v %v", got, ok)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Fatalf("fichiers residuels : %v", entries)
	}
	// Fichier abime : ignore sans erreur, puis reecrit.
	if err := os.WriteFile(path, []byte("{pas du json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("visionneuses"); ok {
		t.Fatal("fichier abime accepte")
	}
	if err := s.Set("visionneuses", p); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Get("visionneuses"); !ok || got != p {
		t.Fatalf("apres reecriture : %+v %v", got, ok)
	}
	// Un placement vide n'est pas retenu.
	if err := s.Set("vide", Placement{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Get("vide"); ok {
		t.Fatal("placement vide retenu")
	}
}
