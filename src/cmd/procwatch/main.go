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
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"procwatch/internal/appinfo"
	"procwatch/internal/autostart"
	"procwatch/internal/config"
	"procwatch/internal/engine"
	"procwatch/internal/executor"
	"procwatch/internal/fileassoc"
	"procwatch/internal/logging"
	"procwatch/internal/platform"
	"procwatch/internal/proc"
	"procwatch/internal/procevents"
	"procwatch/internal/ui"
)

// shutdownGrace laisse aux scripts en cours le temps de se terminer avant la
// fermeture du journal. Ils ne sont jamais interrompus.
const shutdownGrace = 2 * time.Second

type options struct {
	configPath       string
	logLevel         string
	allowMultiple    bool
	console          bool
	autostartMachine string
	webDebug         bool
	webSelfTest      int
	unregisterFiles  bool
	// files sont les fichiers a ouvrir dans les visionneuses (arguments).
	files []string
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
		"niveau de journalisation : off, debug, info, warn, error (surcharge la configuration)")
	flag.BoolVar(&opts.allowMultiple, "allow-multiple", false,
		"autorise le lancement de plusieurs instances")
	flag.BoolVar(&opts.console, "console", false,
		"duplique le journal sur la sortie d'erreur")
	flag.StringVar(&opts.autostartMachine, "autostart-machine", "",
		"usage interne (assistant eleve) : inscrit (enable) ou retire (disable) le demarrage automatique pour tous les utilisateurs, puis quitte")
	flag.BoolVar(&opts.webDebug, "webdebug", false,
		"fenetres web : outils de developpement et entree de menu du diagnostic")
	flag.IntVar(&opts.webSelfTest, "webselftest", 0,
		"usage interne (mesures) : ouvre et ferme N fois la fenetre de diagnostic, puis quitte")
	flag.BoolVar(&opts.unregisterFiles, "unregister-files", false,
		"retire ProcWatch des associations de fichiers (Ouvrir avec), puis quitte")
	flag.BoolVar(&versionFlag, "version", false, "affiche la version et quitte")
	flag.Parse()
	for _, f := range flag.Args() {
		if abs, err := filepath.Abs(f); err == nil {
			opts.files = append(opts.files, abs)
		}
	}

	if versionFlag {
		platform.MessageBox(appinfo.Name, appinfo.Name+" "+appinfo.FullVersion(), false)
		return
	}

	// Mode assistant : lance en eleve par la page d'options pour ecrire la cle
	// Run de la machine. Aucune interface, aucun verrou d'instance unique.
	if opts.autostartMachine != "" {
		os.Exit(applyMachineAutostart(opts))
	}
	if opts.unregisterFiles {
		exe, _ := os.Executable()
		if err := fileassoc.Unregister(exe); err != nil {
			platform.MessageBox(appinfo.Name, "Associations de fichiers : "+err.Error(), true)
			os.Exit(1)
		}
		platform.MessageBox(appinfo.Name, appinfo.Name+" ne figure plus dans « Ouvrir avec ».", false)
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

	// Cache du moteur web : dans le profil local, jamais a cote de
	// l'executable (Program Files en lecture seule, cle USB du mode portable).
	cacheRoot, err := os.UserCacheDir()
	if err != nil {
		cacheRoot = os.TempDir()
	}
	webDataDir := filepath.Join(cacheRoot, appinfo.Name, "WebView2")

	// --- Journal -----------------------------------------------------------
	// Niveau provisoire, le temps de lire la configuration : seuls les
	// avertissements passent. Le journal etant desactive par defaut, un
	// premier lancement ne doit pas creer de fichier pour un simple message
	// d'information.
	logHandle := logging.Setup(logging.Options{
		Path:    logPath,
		Level:   firstNonEmpty(opts.logLevel, "warn"),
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
			// Fichiers a ouvrir : confies a l'instance en cours, qui les
			// affiche. Elle peut etre en train de demarrer : quelques essais.
			if len(opts.files) > 0 {
				for try := 0; try < 15; try++ {
					if platform.ForwardFiles(opts.files) {
						return nil
					}
					time.Sleep(200 * time.Millisecond)
				}
			}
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

	// Le niveau choisi s'applique avant tout autre message, corrections de la
	// configuration comprises : journal desactive, rien n'est ecrit.
	cfg := store.Config()
	logHandle.SetLevel(firstNonEmpty(opts.logLevel, cfg.LogLevel))
	for _, fix := range fixes {
		log.Warn("configuration corrigee automatiquement", "detail", fix)
	}

	// --- Moteur ------------------------------------------------------------
	prober := proc.NewSystemProber(log)
	runner := executor.New(log, executor.DefaultMaxConcurrent)
	eng := engine.New(engine.Deps{
		Prober: prober,
		Runner: runner,
		Log:    log,
		Events: procevents.New(log),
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
		WebDataDir:      webDataDir,
		WebDebug:        opts.webDebug,
		WebSelfTest:     opts.webSelfTest,
		OpenFiles:       opts.files,
		// Seule l'instance qui detient le verrou recoit les fichiers des
		// autres : une instance d'essai (-allow-multiple) ne les intercepte pas.
		ListenFiles: !opts.allowMultiple,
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

// applyMachineAutostart execute l'action demandee par la page d'options sur la
// cle Run de la machine. Le processus est cense etre eleve : sinon, l'echec
// d'acces est simplement signale.
func applyMachineAutostart(opts options) int {
	exePath, err := os.Executable()
	if err != nil {
		platform.MessageBox(appinfo.Name+" - demarrage automatique", err.Error(), true)
		return 1
	}
	configPath, err := config.ResolvePath(opts.configPath)
	if err != nil {
		platform.MessageBox(appinfo.Name+" - demarrage automatique", err.Error(), true)
		return 1
	}
	defaultPath, _ := config.ResolvePath("")
	configIsDefault := strings.EqualFold(configPath, defaultPath)

	switch strings.ToLower(strings.TrimSpace(opts.autostartMachine)) {
	case "enable":
		command := autostart.CommandLine(exePath, configPath, configIsDefault)
		err = autostart.EnableAt(autostart.ScopeMachine, appinfo.Name, command)
	case "disable":
		err = autostart.DisableAt(autostart.ScopeMachine, appinfo.Name)
	default:
		err = fmt.Errorf("valeur -autostart-machine inconnue : %q (attendu enable ou disable)", opts.autostartMachine)
	}
	if err != nil {
		platform.MessageBox(appinfo.Name+" - demarrage automatique", err.Error(), true)
		return 1
	}
	return 0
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
