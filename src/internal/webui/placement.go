package webui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Placement est la position d'une fenetre normale (hors agrandissement), en
// pixels de l'ecran, et son etat agrandi.
type Placement struct {
	Left      int32 `json:"gauche"`
	Top       int32 `json:"haut"`
	Right     int32 `json:"droite"`
	Bottom    int32 `json:"bas"`
	Maximized bool  `json:"agrandie,omitempty"`
}

// Rect est un rectangle en pixels de l'ecran : zone de travail d'un ecran,
// fenetre ouverte.
type Rect struct{ Left, Top, Right, Bottom int32 }

// Valid : rectangle non vide.
func (p Placement) Valid() bool { return p.Right > p.Left && p.Bottom > p.Top }

func (p Placement) width() int32  { return p.Right - p.Left }
func (p Placement) height() int32 { return p.Bottom - p.Top }

func (p Placement) moveTo(x, y int32) Placement {
	w, h := p.width(), p.height()
	p.Left, p.Top, p.Right, p.Bottom = x, y, x+w, y+h
	return p
}

// Fit ramene un placement dans une zone de travail : deplace, et au besoin
// reduit, pour y tenir entierement. Faux si le placement est vide ou ne
// recouvre pas la zone (ecran debranche, definition changee) : le placement
// par defaut s'applique alors.
func Fit(p Placement, work Rect) (Placement, bool) {
	if !p.Valid() || work.Right <= work.Left || work.Bottom <= work.Top {
		return p, false
	}
	if p.Right <= work.Left || p.Left >= work.Right || p.Bottom <= work.Top || p.Top >= work.Bottom {
		return p, false
	}
	w := min(p.width(), work.Right-work.Left)
	h := min(p.height(), work.Bottom-work.Top)
	x := max(work.Left, min(p.Left, work.Right-w))
	y := max(work.Top, min(p.Top, work.Bottom-h))
	return Placement{Left: x, Top: y, Right: x + w, Bottom: y + h, Maximized: p.Maximized}, true
}

// Cascade decale de step pixels vers le bas et la droite un placement dont
// le coin superieur gauche coincide avec celui d'une fenetre deja ouverte,
// pour ne pas les empiler exactement. S'il sortirait de la zone de travail,
// il repart de son coin superieur gauche.
func Cascade(p Placement, open []Rect, step int32, work Rect) Placement {
	const tolerance = 2
	taken := func(q Placement) bool {
		for _, r := range open {
			if abs32(r.Left-q.Left) <= tolerance && abs32(r.Top-q.Top) <= tolerance {
				return true
			}
		}
		return false
	}
	for range 50 {
		if !taken(p) {
			return p
		}
		p = p.moveTo(p.Left+step, p.Top+step)
		if p.Right > work.Right || p.Bottom > work.Bottom {
			p = p.moveTo(work.Left, work.Top)
		}
	}
	return p
}

func abs32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// PlacementStore garde le placement de fenetres nommees dans un petit
// fichier d'etat, a cote de la configuration mais pas dedans : ce n'est pas
// un reglage, et ecrire la configuration a chaque fermeture de fenetre
// declencherait toute la chaine de rechargement (moteur, page d'options).
type PlacementStore struct {
	path string
	mu   sync.Mutex
}

// NewPlacementStore prepare le fichier d'etat ; rien n'est lu ni cree avant
// le premier usage.
func NewPlacementStore(path string) *PlacementStore { return &PlacementStore{path: path} }

func (s *PlacementStore) read() map[string]Placement {
	all := map[string]Placement{}
	if data, err := os.ReadFile(s.path); err == nil {
		_ = json.Unmarshal(data, &all)
	}
	return all
}

// Get rend le placement retenu pour une fenetre. Fichier absent, illisible
// ou placement vide : faux, sans erreur.
func (s *PlacementStore) Get(name string) (Placement, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.read()[name]
	return p, ok && p.Valid()
}

// Set retient le placement d'une fenetre, par ecriture atomique (fichier
// temporaire dans le meme dossier puis renommage). Les autres entrees du
// fichier sont conservees.
func (s *PlacementStore) Set(name string, p Placement) error {
	if !p.Valid() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all := s.read()
	if old, ok := all[name]; ok && old == p {
		return nil
	}
	all[name] = p
	data, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("etat des fenetres : %w", err)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("etat des fenetres : %w", err)
	}
	name2 := tmp.Name()
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name2)
		return fmt.Errorf("etat des fenetres : %w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name2)
		return fmt.Errorf("etat des fenetres : %w", err)
	}
	if err := os.Rename(name2, s.path); err != nil {
		_ = os.Remove(name2)
		return fmt.Errorf("etat des fenetres : %w", err)
	}
	return nil
}
