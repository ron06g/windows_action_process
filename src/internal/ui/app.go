//go:build windows

// Package ui contient toute l'interface utilisateur : icone de notification,
// menu contextuel et fenetres de saisie.
//
// L'application n'a pas de fenetre principale visible. Une fenetre technique
// masquee est neanmoins creee : elle porte la boucle de messages Windows,
// possede l'icone de notification et sert de parent aux boites de dialogue.
//
// Regle absolue : tout appel a walk doit se faire depuis le fil de la boucle
// de messages. Les evenements venus du moteur (goroutine de surveillance)
// passent donc systematiquement par mw.Synchronize.
package ui

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"procwatch/internal/appinfo"
	"procwatch/internal/autostart"
	"procwatch/internal/config"
	"procwatch/internal/engine"
	"procwatch/internal/executor"
	"procwatch/internal/platform"
	"procwatch/internal/proc"
)

// Deps regroupe les dependances de l'interface.
type Deps struct {
	Store  *config.Store
	Engine *engine.Engine
	Runner *executor.Runner
	Prober proc.Prober
	Log    *slog.Logger

	// LogPath et ExePath alimentent les entrees de menu correspondantes.
	LogPath string
	ExePath string
	// ConfigIsDefault indique que la configuration est a l'emplacement par
	// defaut : le demarrage automatique n'a alors pas besoin d'option -config.
	ConfigIsDefault bool
}

// App est l'application graphique.
type App struct {
	deps Deps
	mw   *walk.MainWindow
	ni   *walk.NotifyIcon
	icon *walk.Icon

	actMonitoring    *walk.Action
	actNotifications *walk.Action
	actAutostart     *walk.Action

	rulesOpen bool
}

// New construit l'interface. La boucle de messages n'est pas encore demarree.
func New(deps Deps) (*App, error) {
	if deps.Log == nil {
		deps.Log = slog.Default()
	}

	mw, err := walk.NewMainWindow()
	if err != nil {
		return nil, fmt.Errorf("initialisation de la fenetre technique : %w", err)
	}
	_ = mw.SetTitle(appinfo.Name)

	a := &App{deps: deps, mw: mw}
	a.centerHiddenWindow()

	if icon, err := loadIcon(); err != nil {
		deps.Log.Warn("icone indisponible", "erreur", err)
	} else {
		a.icon = icon
		_ = mw.SetIcon(icon)
	}

	if err := a.buildTray(); err != nil {
		return nil, err
	}
	a.refreshMenu(deps.Store.Config())

	return a, nil
}

// Run demarre la boucle de messages et rend la main a la fermeture.
func (a *App) Run() int {
	defer a.dispose()
	return a.mw.Run()
}

func (a *App) dispose() {
	if a.ni != nil {
		_ = a.ni.Dispose()
		a.ni = nil
	}
}

// centerHiddenWindow positionne la fenetre technique au centre de l'ecran.
// Elle reste invisible, mais les boites de dialogue se centrent sur elle.
func (a *App) centerHiddenWindow() {
	const w, h = 760, 520
	sw := int(win.GetSystemMetrics(win.SM_CXSCREEN))
	sh := int(win.GetSystemMetrics(win.SM_CYSCREEN))
	if sw <= 0 || sh <= 0 {
		return
	}
	_ = a.mw.SetBounds(walk.Rectangle{X: (sw - w) / 2, Y: (sh - h) / 2, Width: w, Height: h})
}

// ---------------------------------------------------------------------------
// Zone de notification
// ---------------------------------------------------------------------------

func (a *App) buildTray() error {
	ni, err := walk.NewNotifyIcon(a.mw)
	if err != nil {
		return fmt.Errorf("creation de l'icone de notification : %w", err)
	}
	a.ni = ni

	if a.icon != nil {
		_ = ni.SetIcon(a.icon)
	}
	_ = ni.SetToolTip(appinfo.Name)

	// Clic gauche : acces direct au gestionnaire de regles.
	ni.MouseDown().Attach(func(_, _ int, button walk.MouseButton) {
		if button == walk.LeftButton {
			a.showRules()
		}
	})

	actions := a.ni.ContextMenu().Actions()

	add := func(text string, handler func()) (*walk.Action, error) {
		act := walk.NewAction()
		if err := act.SetText(text); err != nil {
			return nil, err
		}
		if handler != nil {
			act.Triggered().Attach(handler)
		}
		if err := actions.Add(act); err != nil {
			return nil, err
		}
		return act, nil
	}
	addCheck := func(text string, handler func()) (*walk.Action, error) {
		act, err := add(text, handler)
		if err != nil {
			return nil, err
		}
		if err := act.SetCheckable(true); err != nil {
			return nil, err
		}
		return act, nil
	}
	sep := func() error { return actions.Add(walk.NewSeparatorAction()) }

	if _, err := add("Ajouter un suivi...", a.addWatcher); err != nil {
		return err
	}
	if _, err := add("Gerer les regles...", a.showRules); err != nil {
		return err
	}
	if err := sep(); err != nil {
		return err
	}

	if a.actMonitoring, err = addCheck("Surveillance active", a.toggleMonitoring); err != nil {
		return err
	}
	if a.actNotifications, err = addCheck("Notifications", a.toggleNotifications); err != nil {
		return err
	}
	if a.actAutostart, err = addCheck("Demarrer avec Windows", a.toggleAutostart); err != nil {
		return err
	}
	if err := sep(); err != nil {
		return err
	}

	if _, err := add("Recharger la configuration", a.reloadConfig); err != nil {
		return err
	}
	if _, err := add("Editer config.json...", a.openConfig); err != nil {
		return err
	}
	if _, err := add("Ouvrir le journal...", a.openLog); err != nil {
		return err
	}
	if err := sep(); err != nil {
		return err
	}

	if _, err := add("A propos", a.showAbout); err != nil {
		return err
	}
	if _, err := add("Quitter", a.quit); err != nil {
		return err
	}

	return a.ni.SetVisible(true)
}

// ---------------------------------------------------------------------------
// Implementation des interfaces du moteur
// ---------------------------------------------------------------------------

// Notify implemente engine.Notifier : affiche une bulle Windows.
func (a *App) Notify(title, message string) {
	a.mw.Synchronize(func() {
		if a.ni != nil {
			_ = a.ni.ShowInfo(title, message)
		}
	})
}

// OnEngineChange recoit l'etat publie par le moteur, depuis sa goroutine.
func (a *App) OnEngineChange(snapshot engine.Snapshot) {
	a.mw.Synchronize(func() { a.applySnapshot(snapshot) })
}

// OnConfigChange est appelee apres tout enregistrement de la configuration.
func (a *App) OnConfigChange(cfg config.Config) {
	a.mw.Synchronize(func() { a.refreshMenu(cfg) })
}

func (a *App) applySnapshot(s engine.Snapshot) {
	if a.ni == nil {
		return
	}

	state := "surveillance suspendue"
	if s.Enabled {
		state = "surveillance active"
	}
	tip := fmt.Sprintf("%s - %s\n%d regle(s) active(s), %d processus detecte(s)",
		appinfo.Name, state, s.ActiveCount(), s.RunningCount())
	if s.ListError != "" {
		tip = appinfo.Name + " - erreur de lecture des processus"
	}

	// L'infobulle systeme est limitee a 127 caracteres.
	_ = a.ni.SetToolTip(truncate(tip, 120))
}

func (a *App) refreshMenu(cfg config.Config) {
	if a.actMonitoring != nil {
		_ = a.actMonitoring.SetChecked(cfg.MonitoringEnabled)
	}
	if a.actNotifications != nil {
		_ = a.actNotifications.SetChecked(cfg.NotificationsEnabled)
	}
	if a.actAutostart != nil {
		enabled, _, err := autostart.Enabled(appinfo.Name)
		if err != nil {
			a.deps.Log.Warn("lecture du demarrage automatique impossible", "erreur", err)
		}
		_ = a.actAutostart.SetChecked(enabled)
	}
}

// ---------------------------------------------------------------------------
// Actions du menu
// ---------------------------------------------------------------------------

func (a *App) addWatcher() {
	cfg := a.deps.Store.Config()

	draft := config.Watcher{ID: cfg.NewID(), Enabled: true}
	saved, ok := runWatcherDialog(a.mw, a.dialogDeps(), draft, true)
	if !ok {
		return
	}

	err := a.deps.Store.Update(func(c *config.Config) error {
		// L'identifiant est recalcule au moment de l'ecriture : la
		// configuration a pu changer pendant la saisie.
		if c.IndexByID(saved.ID) >= 0 {
			saved.ID = c.NewID()
		}
		c.Upsert(saved)
		return nil
	})
	if err != nil {
		showError(a.mw, "Enregistrement impossible", err)
		return
	}

	a.deps.Log.Info("regle ajoutee", "regle", saved.Name, "processus", saved.ProcessName)
}

func (a *App) showRules() {
	if a.rulesOpen {
		return
	}
	a.rulesOpen = true
	defer func() { a.rulesOpen = false }()

	if err := runRulesDialog(a.mw, a.dialogDeps()); err != nil {
		showError(a.mw, "Gestionnaire de regles", err)
	}
}

func (a *App) toggleMonitoring() {
	next := !a.deps.Store.Config().MonitoringEnabled
	err := a.deps.Store.Update(func(c *config.Config) error {
		c.MonitoringEnabled = next
		return nil
	})
	if err != nil {
		showError(a.mw, "Enregistrement impossible", err)
	}
	a.refreshMenu(a.deps.Store.Config())
	a.deps.Log.Info("surveillance basculee", "active", next)
}

func (a *App) toggleNotifications() {
	next := !a.deps.Store.Config().NotificationsEnabled
	err := a.deps.Store.Update(func(c *config.Config) error {
		c.NotificationsEnabled = next
		return nil
	})
	if err != nil {
		showError(a.mw, "Enregistrement impossible", err)
	}
	a.refreshMenu(a.deps.Store.Config())
}

func (a *App) toggleAutostart() {
	enabled, _, err := autostart.Enabled(appinfo.Name)
	if err != nil {
		showError(a.mw, "Demarrage automatique", err)
		return
	}

	if enabled {
		err = autostart.Disable(appinfo.Name)
	} else {
		command := autostart.CommandLine(a.deps.ExePath, a.deps.Store.Path(), a.deps.ConfigIsDefault)
		err = autostart.Enable(appinfo.Name, command)
	}
	if err != nil {
		showError(a.mw, "Demarrage automatique", err)
	}

	a.refreshMenu(a.deps.Store.Config())
}

func (a *App) reloadConfig() {
	fixes, err := a.deps.Store.Load()
	if err != nil {
		showError(a.mw, "Rechargement de la configuration", err)
		return
	}

	cfg := a.deps.Store.Config()
	message := fmt.Sprintf("Configuration rechargee.\n\n%d regle(s), intervalle %d s.",
		len(cfg.Watchers), cfg.PollIntervalSeconds)
	if len(fixes) > 0 {
		message += "\n\nCorrections appliquees :\n- " + strings.Join(fixes, "\n- ")
	}
	showInfo(a.mw, appinfo.Name, message)
}

func (a *App) openConfig() {
	path := a.deps.Store.Path()
	if err := platform.OpenWithDefaultApp(path); err != nil {
		showError(a.mw, "Ouverture de la configuration", err)
	}
}

func (a *App) openLog() {
	if a.deps.LogPath == "" {
		showWarning(a.mw, appinfo.Name, "Aucun journal n'est actif.")
		return
	}
	if err := platform.OpenWithDefaultApp(a.deps.LogPath); err != nil {
		showError(a.mw, "Ouverture du journal", err)
	}
}

func (a *App) showAbout() {
	runAboutDialog(a.mw, a.deps, a.icon)
}

func (a *App) quit() {
	a.deps.Log.Info("fermeture demandee par l'utilisateur")
	walk.App().Exit(0)
}

func (a *App) dialogDeps() dialogDeps {
	return dialogDeps{
		store:  a.deps.Store,
		engine: a.deps.Engine,
		runner: a.deps.Runner,
		prober: a.deps.Prober,
		log:    a.deps.Log,
		icon:   a.icon,
	}
}

// dialogDeps est le sous-ensemble de dependances necessaire aux fenetres.
type dialogDeps struct {
	store  *config.Store
	engine *engine.Engine
	runner *executor.Runner
	prober proc.Prober
	log    *slog.Logger
	icon   *walk.Icon
}
