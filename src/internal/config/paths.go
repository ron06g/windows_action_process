package config

import (
	"os"
	"path/filepath"
	"strings"

	"procwatch/internal/appinfo"
)

// ExecutableDir retourne le repertoire contenant l'executable en cours.
func ExecutableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Dir(exe), nil
}

// ResolvePath determine l'emplacement du fichier de configuration.
//
// Ordre de priorite :
//  1. l'option -config de la ligne de commande ;
//  2. la variable d'environnement PROCWATCH_CONFIG ;
//  3. config.json dans le repertoire de l'executable (mode portable).
//
// Le repertoire n'est pas cree ici : Store.Load s'en charge.
func ResolvePath(override string) (string, error) {
	if p := strings.TrimSpace(override); p != "" {
		return absolute(p)
	}
	if p := strings.TrimSpace(os.Getenv(appinfo.EnvConfigPath)); p != "" {
		return absolute(p)
	}
	dir, err := ExecutableDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, appinfo.ConfigFileName), nil
}

// DefaultLogPath retourne le chemin du journal, a cote de l'executable.
func DefaultLogPath() (string, error) {
	dir, err := ExecutableDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, appinfo.LogFileName), nil
}

func absolute(p string) (string, error) {
	p = strings.Trim(p, `"`)
	if filepath.IsAbs(p) {
		return filepath.Clean(p), nil
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return abs, nil
}

// DirWritable verifie que l'on peut ecrire dans un repertoire, sans laisser de
// trace. Utilise pour produire un message d'erreur explicite lorsque
// l'executable est place dans un dossier protege (Program Files).
func DirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".procwatch-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}
