// Package logging configure le journal de l'application.
//
// L'application n'ayant pas de console (compilation -H windowsgui), le journal
// fichier est le seul moyen de diagnostiquer un script qui ne se declenche pas.
// Il est desactive par defaut (niveau "off") : le fichier n'est cree qu'a la
// premiere ecriture reelle, de sorte qu'un journal desactive ne laisse aucune
// trace sur le disque. Une rotation par taille l'empeche de grossir
// indefiniment.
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
	// Level vaut off, debug, info, warn ou error.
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
	// Err est reserve aux erreurs de preparation du journal. Le fichier
	// n'etant ouvert qu'a la premiere ecriture, un echec d'ouverture fait
	// simplement perdre les messages, sans arreter l'application.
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
		h.file = newRotatingFile(opts.Path, opts.MaxSizeBytes, opts.Keep)
		writers = append(writers, h.file)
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

// LevelOff est au-dessus de tous les niveaux : aucun message ne passe.
const LevelOff = slog.Level(1 << 10)

// ParseLevel convertit le libelle de configuration en niveau slog.
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "off":
		return LevelOff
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
