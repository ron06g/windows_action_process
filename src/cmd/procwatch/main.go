//go:build windows

// Commande procwatch : point d'entree de l'application.
//
// Ce fichier ne contient que le cablage des modules. Toute la logique vit dans
// internal/ : configuration, moteur, execution, interface. C'est ce decoupage
// qui permettra, sans reecriture, d'ajouter par exemple un mode service
// Windows ou une interface en ligne de commande.
package main

import (
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"procwatch/internal/appinfo"
	"procwatch/internal/config"
	"procwatch/internal/engine"
	"procwatch/internal/executor"
	"procwatch/internal/logging"
	"procwatch/internal/platform"
	"procwatch/internal/proc"
	"procwatch/internal/ui"
)

// shutdownGrace laisse aux scripts en cours le temps de se terminer avant la
// fermeture du journal. Ils ne sont jamais interrompus.
const shutdownGrace = 2 * time.Second

type options struct {
	configPath    string
	logLevel      string
	allowMultiple bool
	console       bool
}

func main() {
	// L'interface graphique Windows impose que la boucle de messages tourne
	// toujours sur le meme thread systeme.
	runtime.LockOSThread()

	var (
		opts        options
		versionFlag bool
	)

	flag.StringVar(&opts.configPath, "config", "",
		"chemin du fichier de configuration (defaut : config.json a cote de l'executable)")
	flag.StringVar(&opts.logLevel, "loglevel", "",
		"niveau de journalisation : debug, info, warn, error (surcharge la configuration)")
	flag.BoolVar(&opts.allowMultiple, "allow-multiple", false,
		"autorise le lancement de plusieurs instances")
	flag.BoolVar(&opts.console, "console", false,
		"duplique le journal sur la sortie d'erreur")
	flag.BoolVar(&versionFlag, "version", false, "affiche la version et quitte")
	flag.Parse()

	if versionFlag {
		platform.MessageBox(appinfo.Name, appinfo.Name+" "+appinfo.FullVersion(), false)
		return
	}

	if err := run(opts); err != nil {
		// Sans console, la boite de dialogue native est le seul canal
		// disponible pour signaler un echec de demarrage.
		platform.MessageBox(appinfo.Name+" - erreur de demarrage", err.Error(), true)
		os.Exit(1)
	}
}

func run(opts options) error {
	// --- Emplacements ------------------------------------------------------
	configPath, err := config.ResolvePath(opts.configPath)
	if err != nil {
		return fmt.Errorf("determination du fichier de configuration : %w", err)
	}
	defaultPath, _ := config.ResolvePath("")
	configIsDefault := strings.EqualFold(configPath, defaultPath)

	logPath, _ := config.DefaultLogPath()
	exePath, _ := os.Executable()

	// --- Journal -----------------------------------------------------------
	logHandle := logging.Setup(logging.Options{
		Path:    logPath,
		Level:   firstNonEmpty(opts.logLevel, "info"),
		Console: opts.console,
	})
	defer func() { _ = logHandle.Close() }()

	log := logHandle.Logger
	if logHandle.Err != nil {
		// Un dossier en lecture seule ne doit pas empecher l'application de
		// fonctionner : seul le journal fichier est perdu.
		logPath = ""
	}

	// --- Instance unique ---------------------------------------------------
	if !opts.allowMultiple {
		instance, already, err := platform.AcquireSingleInstance(appinfo.Name)
		if instance != nil {
			defer instance.Release()
		}
		if err != nil {
			log.Warn("verrou d'instance unique indisponible", "erreur", err)
		} else if already {
			platform.MessageBox(appinfo.Name,
				appinfo.Name+" est deja en cours d'execution.\n\n"+
					"Son icone se trouve dans la zone de notification, pres de l'horloge.", false)
			return nil
		}
	}

	// --- Configuration -----------------------------------------------------
	store := config.NewStore(configPath, log)
	fixes, err := store.Load()
	if err != nil {
		return fmt.Errorf("%w\n\nFichier : %s", err, configPath)
	}
	for _, fix := range fixes {
		log.Warn("configuration corrigee automatiquement", "detail", fix)
	}

	cfg := store.Config()
	logHandle.SetLevel(firstNonEmpty(opts.logLevel, cfg.LogLevel))

	// --- Moteur ------------------------------------------------------------
	prober := proc.NewSystemProber(log)
	runner := executor.New(log, executor.DefaultMaxConcurrent)
	eng := engine.New(engine.Deps{
		Prober: prober,
		Runner: runner,
		Log:    log,
	})

	// --- Interface ---------------------------------------------------------
	app, err := ui.New(ui.Deps{
		Store:           store,
		Engine:          eng,
		Runner:          runner,
		Prober:          prober,
		Log:             log,
		LogPath:         logPath,
		ExePath:         exePath,
		ConfigIsDefault: configIsDefault,
	})
	if err != nil {
		return fmt.Errorf("%w\n\nVerifiez que l'executable a bien ete compile avec "+
			"le fichier de ressources rsrc.syso (voir _compilation.bat)", err)
	}

	eng.SetNotifier(app)
	eng.OnChange(app.OnEngineChange)

	// Toute ecriture de la configuration se propage au moteur et au menu.
	store.OnChange(func(c config.Config) {
		logHandle.SetLevel(firstNonEmpty(opts.logLevel, c.LogLevel))
		eng.SetConfig(c)
		app.OnConfigChange(c)
	})

	log.Info("demarrage",
		"version", appinfo.FullVersion(),
		"configuration", configPath,
		"journal", orNone(logPath),
		"regles", len(cfg.Watchers))

	eng.Start(cfg)

	code := app.Run()

	eng.Stop()
	if !runner.Wait(shutdownGrace) {
		log.Warn("des scripts sont encore en cours d'execution", "en_cours", runner.Inflight())
	}
	log.Info("arret", "code", code)

	return nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func orNone(s string) string {
	if s == "" {
		return "(desactive)"
	}
	return s
}
