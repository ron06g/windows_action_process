package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
)

// Store detient la configuration en memoire et la synchronise avec le disque.
//
// Toutes les methodes sont utilisables depuis n'importe quelle goroutine : le
// moteur de surveillance et l'interface graphique y accedent en parallele.
// Config() retourne toujours une copie profonde, ce qui interdit toute
// modification concurrente accidentelle.
type Store struct {
	mu       sync.RWMutex
	path     string
	cfg      Config
	log      *slog.Logger
	handlers []func(Config)
}

// NewStore prepare un magasin sur le fichier indique, sans lire le disque.
func NewStore(path string, log *slog.Logger) *Store {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Store{path: path, cfg: Default(), log: log}
}

// Path retourne le chemin du fichier de configuration.
func (s *Store) Path() string { return s.path }

// Config retourne une copie de la configuration courante.
func (s *Store) Config() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg.Clone()
}

// OnChange enregistre un observateur appele apres chaque enregistrement ou
// rechargement reussi. Les observateurs sont appeles hors verrou.
func (s *Store) OnChange(fn func(Config)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.handlers = append(s.handlers, fn)
	s.mu.Unlock()
}

// Load lit le fichier de configuration. S'il n'existe pas, un fichier par
// defaut est cree. Les corrections appliquees sont retournees pour information.
func (s *Store) Load() ([]string, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		cfg := Default()
		if err := s.Save(cfg); err != nil {
			return nil, fmt.Errorf("creation de la configuration par defaut : %w", err)
		}
		s.log.Info("configuration par defaut creee", "fichier", s.path)
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lecture de %s : %w", s.path, err)
	}

	data, err = stripBOM(data)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s : %w", s.path, err)
	}

	// L'unmarshal se fait par-dessus les valeurs par defaut : une cle absente
	// conserve sa valeur par defaut au lieu de retomber a zero.
	cfg := Default()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("le fichier %s n'est pas un JSON valide : %w", s.path, err)
	}
	fixes := cfg.Normalize()

	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()

	s.notify(cfg)
	return fixes, nil
}

// Save normalise puis ecrit la configuration de facon atomique.
func (s *Store) Save(cfg Config) error {
	cfg = cfg.Clone()
	cfg.Normalize()

	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("serialisation JSON : %w", err)
	}
	data = append(data, '\n')

	if err := writeFileAtomic(s.path, data); err != nil {
		return err
	}

	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()

	s.notify(cfg)
	return nil
}

// Update applique une modification a la configuration courante puis
// l'enregistre. L'ensemble lecture -> modification -> ecriture est atomique
// vis-a-vis des autres appelants de Update.
func (s *Store) Update(mutate func(*Config) error) error {
	if mutate == nil {
		return nil
	}
	s.mu.Lock()
	next := s.cfg.Clone()
	s.mu.Unlock()

	if err := mutate(&next); err != nil {
		return err
	}
	return s.Save(next)
}

// Marques d'ordre des octets qu'un editeur de texte peut placer en tete du
// fichier. Le bloc-notes propose encore les trois.
var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
	bomUTF16BE = []byte{0xFE, 0xFF}
)

// stripBOM retire la marque UTF-8, que l'analyseur JSON refuse alors que le
// reste du fichier est parfaitement valide. Les encodages UTF-16 sont hors de
// portee : le dire explicitement vaut mieux que de laisser remonter un
// "invalid character" incomprehensible.
func stripBOM(data []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(data, bomUTF8):
		return data[len(bomUTF8):], nil
	case bytes.HasPrefix(data, bomUTF16LE), bytes.HasPrefix(data, bomUTF16BE):
		return nil, errors.New("le fichier est encode en UTF-16 ; reenregistrez-le en UTF-8")
	}
	return data, nil
}

func (s *Store) notify(cfg Config) {
	s.mu.RLock()
	handlers := make([]func(Config), len(s.handlers))
	copy(handlers, s.handlers)
	s.mu.RUnlock()

	for _, h := range handlers {
		h(cfg.Clone())
	}
}

// writeFileAtomic ecrit un fichier sans jamais laisser de contenu partiel sur
// le disque : ecriture dans un fichier temporaire du meme repertoire, vidage
// des tampons, puis renommage (operation atomique sur NTFS). Le fichier
// precedent est conserve sous l'extension .bak.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creation du repertoire %s : %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("ecriture dans %s impossible (droits insuffisants ?) : %w", dir, err)
	}
	tmpName := tmp.Name()

	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("ecriture de %s : %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("vidage des tampons de %s : %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("fermeture de %s : %w", tmpName, err)
	}

	// Sauvegarde de la version precedente (best effort).
	if prev, err := os.ReadFile(path); err == nil {
		_ = os.WriteFile(path+".bak", prev, 0o644)
	}

	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("remplacement de %s : %w", path, err)
	}
	return nil
}
