// Package logging configure le journal de l'application.
//
// L'application n'ayant pas de console (compilation -H windowsgui), le journal
// fichier est le seul moyen de diagnostiquer un script qui ne se declenche pas.
// Il est donc volontairement toujours actif, avec rotation par taille pour ne
// jamais grossir indefiniment.
package logging

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

// Options parametre l'initialisation du journal.
type Options struct {
	// Path est le fichier journal. Vide, seule la sortie standard est utilisee.
	Path string
	// Level vaut debug, info, warn ou error.
	Level string
	// MaxSizeBytes declenche la rotation (0 = valeur par defaut).
	MaxSizeBytes int64
	// Keep est le nombre de fichiers de rotation conserves.
	Keep int
	// Console duplique le journal sur la sortie d'erreur (build console/debug).
	Console bool
}

// Handle regroupe le journal et ses ressources.
type Handle struct {
	Logger *slog.Logger
	Path   string
	// Err contient l'erreur d'ouverture du fichier, le cas echeant. Elle n'est
	// pas bloquante : l'application demarre malgre tout.
	Err error

	level *slog.LevelVar
	file  *rotatingFile
}

// Setup construit le journal. La fonction ne retourne jamais d'erreur fatale :
// si le fichier ne peut pas etre ouvert (dossier protege), l'application
// continue avec un journal muet et Handle.Err renseigne.
func Setup(opts Options) *Handle {
	lv := new(slog.LevelVar)
	lv.Set(ParseLevel(opts.Level))

	h := &Handle{Path: opts.Path, level: lv}

	var writers []io.Writer
	if opts.Path != "" {
		f, err := newRotatingFile(opts.Path, opts.MaxSizeBytes, opts.Keep)
		if err != nil {
			h.Err = err
		} else {
			h.file = f
			writers = append(writers, f)
		}
	}
	if opts.Console {
		writers = append(writers, os.Stderr)
	}

	var w io.Writer
	switch len(writers) {
	case 0:
		w = io.Discard
	case 1:
		w = writers[0]
	default:
		w = io.MultiWriter(writers...)
	}

	handler := slog.NewTextHandler(w, &slog.HandlerOptions{Level: lv})
	h.Logger = slog.New(handler)
	return h
}

// SetLevel change le niveau a chaud, lors d'un rechargement de configuration.
func (h *Handle) SetLevel(level string) {
	if h == nil || h.level == nil {
		return
	}
	h.level.Set(ParseLevel(level))
}

// Close ferme le fichier journal.
func (h *Handle) Close() error {
	if h == nil || h.file == nil {
		return nil
	}
	return h.file.Close()
}

// ParseLevel convertit le libelle de configuration en niveau slog.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
