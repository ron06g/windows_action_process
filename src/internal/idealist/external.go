package idealist

import (
	"crypto/sha256"
	"os"
	"sync"
	"time"
)

// ExternalWatch repere les modifications des fichiers de liste faites hors
// d'IdeaList : autre poste (client de synchronisation), editeur de texte,
// script. IdeaList annonce ses propres ecritures (Expect) : un contenu
// qu'elle a ecrit n'est jamais signale.
//
// Check ne lit un fichier que si sa taille ou sa date ont change : au repos,
// une verification coute un appel systeme par fichier.
type ExternalWatch struct {
	mu    sync.Mutex
	files map[string]*watchedFile
}

type watchedFile struct {
	ready  bool // etat de reference pris (premiere verification faite)
	exists bool
	size   int64
	mod    time.Time
	sum    [32]byte
	own    [32]byte // contenu de la derniere ecriture annoncee par IdeaList
	hasOwn bool
}

// NewExternalWatch cree une surveillance vide.
func NewExternalWatch() *ExternalWatch {
	return &ExternalWatch{files: map[string]*watchedFile{}}
}

// Track fixe les fichiers suivis. Un fichier nouveau prend son etat de
// reference a la verification suivante, sans etre signale ; un fichier qui
// n'est plus suivi est oublie.
func (w *ExternalWatch) Track(paths []string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	keep := map[string]bool{}
	for _, p := range paths {
		keep[p] = true
		if w.files[p] == nil {
			w.files[p] = &watchedFile{}
		}
	}
	for p := range w.files {
		if !keep[p] {
			delete(w.files, p)
		}
	}
}

// Expect annonce une ecriture d'IdeaList, avant qu'elle n'ait lieu : une
// verification qui tomberait entre l'ecriture et l'annonce la prendrait
// sinon pour une modification exterieure.
func (w *ExternalWatch) Expect(path string, data []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if f := w.files[path]; f != nil {
		f.own, f.hasOwn = sha256.Sum256(data), true
	}
}

// Check rend les fichiers modifies hors d'IdeaList depuis la verification
// precedente. Un fichier supprime n'est pas signale (un client de
// synchronisation supprime parfois avant de recreer) ; recree avec un autre
// contenu, il l'est. Les lectures se font hors du verrou.
func (w *ExternalWatch) Check() []string {
	w.mu.Lock()
	paths := make([]string, 0, len(w.files))
	for p := range w.files {
		paths = append(paths, p)
	}
	w.mu.Unlock()

	var changed []string
	for _, p := range paths {
		var exists bool
		var size int64
		var mod time.Time
		if fi, err := os.Stat(p); err == nil {
			exists, size, mod = true, fi.Size(), fi.ModTime()
		} else if !os.IsNotExist(err) {
			continue // illisible pour l'instant : nouvel essai a la verification suivante
		}

		w.mu.Lock()
		f := w.files[p]
		same := f == nil || (f.ready && f.exists == exists && f.size == size && f.mod.Equal(mod))
		w.mu.Unlock()
		if same {
			continue
		}

		var sum [32]byte
		if exists {
			data, err := os.ReadFile(p)
			if err != nil {
				continue
			}
			sum = sha256.Sum256(data)
		}

		w.mu.Lock()
		if f = w.files[p]; f != nil {
			external := f.ready && exists && (!f.exists || sum != f.sum) && !(f.hasOwn && sum == f.own)
			f.ready, f.exists, f.size, f.mod, f.sum = true, exists, size, mod, sum
			if external {
				changed = append(changed, p)
			}
		}
		w.mu.Unlock()
	}
	return changed
}
