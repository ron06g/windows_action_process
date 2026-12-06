package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

const (
	defaultMaxSize = 1 << 20 // 1 Mo
	defaultKeep    = 2
)

// rotatingFile est un io.Writer qui bascule sur un nouveau fichier des que la
// taille limite est atteinte. Volontairement minimaliste : pas de dependance
// externe pour une fonction aussi simple.
//
// Le fichier n'est ouvert qu'a la premiere ecriture : un journal desactive
// (niveau "off") ne cree rien sur le disque.
type rotatingFile struct {
	mu      sync.Mutex
	path    string
	maxSize int64
	keep    int
	file    *os.File
	size    int64
}

func newRotatingFile(path string, maxSize int64, keep int) *rotatingFile {
	if maxSize <= 0 {
		maxSize = defaultMaxSize
	}
	if keep < 0 {
		keep = defaultKeep
	}
	return &rotatingFile{path: path, maxSize: maxSize, keep: keep}
}

func (r *rotatingFile) open() error {
	if dir := filepath.Dir(r.path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creation du repertoire de journal %s : %w", dir, err)
		}
	}
	f, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("ouverture du journal %s : %w", r.path, err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("etat du journal %s : %w", r.path, err)
	}
	r.file = f
	r.size = info.Size()
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file == nil {
		if err := r.open(); err != nil {
			// Dossier protege ou disque plein : le message est perdu, mais
			// l'application ne doit pas s'arreter pour autant.
			return len(p), nil
		}
	}
	if r.size+int64(len(p)) > r.maxSize {
		if err := r.rotate(); err != nil {
			// La rotation a echoue : on continue d'ecrire dans le fichier
			// courant plutot que de perdre le message.
			r.size = 0
		}
		if r.file == nil {
			return len(p), nil
		}
	}

	n, err := r.file.Write(p)
	r.size += int64(n)
	return n, err
}

// rotate ferme le fichier courant, decale les archives puis rouvre un fichier
// vide. procwatch.log -> procwatch.log.1 -> procwatch.log.2 -> supprime.
func (r *rotatingFile) rotate() error {
	if err := r.file.Close(); err != nil {
		return err
	}
	r.file = nil

	for i := r.keep; i >= 1; i-- {
		src := fmt.Sprintf("%s.%d", r.path, i)
		if i == r.keep {
			_ = os.Remove(src)
			continue
		}
		_ = os.Rename(src, fmt.Sprintf("%s.%d", r.path, i+1))
	}
	if r.keep >= 1 {
		_ = os.Rename(r.path, r.path+".1")
	} else {
		_ = os.Remove(r.path)
	}

	return r.open()
}

func (r *rotatingFile) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}
