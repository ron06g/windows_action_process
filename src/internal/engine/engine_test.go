package engine

import (
	"context"
	"testing"
	"time"

	"procwatch/internal/config"
	"procwatch/internal/executor"
	"procwatch/internal/proc"
)

// --- doublures de test -----------------------------------------------------

type fakeProber struct {
	processes []proc.Process
	cmdlines  map[int32]string
	windows   []proc.Window
	err       error
	// windowCalls compte les enumerations de fenetres, pour verifier qu'elles
	// n'ont pas lieu quand aucune regle n'en a besoin.
	windowCalls int
}

func (f *fakeProber) List() ([]proc.Process, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.processes, nil
}

func (f *fakeProber) Cmdline(pid int32) (string, error) {
	if f.cmdlines == nil {
		return "", nil
	}
	return f.cmdlines[pid], nil
}

func (f *fakeProber) Windows() ([]proc.Window, error) {
	f.windowCalls++
	return f.windows, nil
}

func (f *fakeProber) set(processes ...proc.Process) { f.processes = processes }

type fakeRunner struct {
	specs []executor.Spec
}

func (f *fakeRunner) Run(_ context.Context, spec executor.Spec) {
	f.specs = append(f.specs, spec)
}

func (f *fakeRunner) commands() []string {
	out := make([]string, 0, len(f.specs))
	for _, s := range f.specs {
		out = append(out, s.Command)
	}
	return out
}

func (f *fakeRunner) reset() { f.specs = nil }

type fakeEventSource struct {
	subscribes   []EventOptions
	unsubscribes int
	err          error
	wake         func(string)
}

func (f *fakeEventSource) Subscribe(opts EventOptions, wake func(string)) error {
	if f.err != nil {
		return f.err
	}
	f.subscribes = append(f.subscribes, opts)
	f.wake = wake
	return nil
}

func (f *fakeEventSource) Unsubscribe() { f.unsubscribes++ }

// --- utilitaires -----------------------------------------------------------

type harness struct {
	engine *Engine
	prober *fakeProber
	runner *fakeRunner
	now    time.Time
}

func newHarness(t *testing.T, cfg config.Config) *harness {
	t.Helper()

	h := &harness{
		prober: &fakeProber{},
		runner: &fakeRunner{},
		now:    time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
	}
	h.engine = New(Deps{
		Prober: h.prober,
		Runner: h.runner,
		Now:    func() time.Time { return h.now },
	})
	h.engine.applyConfig(cfg, true)
	return h
}

func (h *harness) advance(d time.Duration) { h.now = h.now.Add(d) }

func (h *harness) assertCommands(t *testing.T, want ...string) {
	t.Helper()
	got := h.runner.commands()
	if len(got) != len(want) {
		t.Fatalf("commandes executees = %v, attendu %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("commande %d = %q, attendu %q", i, got[i], want[i])
		}
	}
}

func baseConfig(watchers ...config.Watcher) config.Config {
	cfg := config.Default()
	cfg.Watchers = watchers
	return cfg
}

func watcher() config.Watcher {
	return config.Watcher{
		ID:          "rule-001",
		Name:        "Jeu",
		ProcessName: "game.exe",
		InitScript:  "init.bat",
		StartScript: "start.bat",
		StopScript:  "stop.bat",
		Enabled:     true,
	}
}

func processes(names ...string) []proc.Process {
	out := make([]proc.Process, 0, len(names))
	for i, n := range names {
		out = append(out, proc.Process{PID: int32(1000 + i), Name: n})
	}
	return out
}

// --- tests -----------------------------------------------------------------

func TestFirstCycleDoesNotFireWhenProcessAlreadyRunning(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))
	h.prober.set(processes("game.exe")...)

	h.engine.tick()

	h.assertCommands(t)
	if !h.engine.byID["rule-001"].running {
		t.Fatal("l'etat interne doit refleter la presence du processus")
	}
}

func TestFirstCycleFiresWhenConfigured(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.FireOnInitialState = true

	h := newHarness(t, cfg)
	h.prober.set(processes("game.exe")...)

	h.engine.tick()

	h.assertCommands(t, "start.bat")
}

func TestStartAndStopTransitions(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))

	// Cycle initial : processus absent.
	h.engine.tick()
	h.assertCommands(t)

	// Apparition.
	h.prober.set(processes("GAME.EXE")...) // la casse doit etre ignoree
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat")

	// Toujours present : aucun nouveau declenchement.
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat")

	// Disparition.
	h.prober.set()
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat", "stop.bat")
}

func TestInitScriptFiresAfterDelayWhenProcessAbsent(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)

	h.engine.tick() // t = 0
	h.assertCommands(t)

	h.advance(6 * time.Second)
	h.engine.tick()
	h.assertCommands(t) // le delai n'est pas ecoule

	h.advance(5 * time.Second) // t = 11 s
	h.engine.tick()
	h.assertCommands(t, "init.bat")

	// Le script d'initialisation ne doit jamais etre rejoue.
	h.advance(30 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "init.bat")
}

func TestInitScriptCancelledWhenProcessAppearsInTime(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)
	h.engine.tick()

	h.advance(4 * time.Second)
	h.prober.set(processes("game.exe")...)
	h.engine.tick()
	h.assertCommands(t, "start.bat")

	h.advance(20 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat") // pas d'init
}

func TestInitScriptSkippedWhenProcessPresentAtStartup(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	h.advance(30 * time.Second)
	h.engine.tick()

	h.assertCommands(t)
}

func TestInitConditionAlwaysFiresWhateverTheState(t *testing.T) {
	w := watcher()
	w.InitCondition = config.InitAlways

	cfg := baseConfig(w)
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)
	h.prober.set(processes("game.exe")...) // le processus est la des le depart

	h.engine.tick()
	h.assertCommands(t) // rien avant l'echeance

	h.advance(11 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "init.bat")

	// Une seule fois, comme pour les autres conditions.
	h.advance(30 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "init.bat")
}

func TestInitConditionAlwaysSurvivesAnApparition(t *testing.T) {
	w := watcher()
	w.InitCondition = config.InitAlways

	cfg := baseConfig(w)
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)
	h.engine.tick()

	// L'apparition du processus ne referme plus la fenetre d'initialisation.
	h.advance(4 * time.Second)
	h.prober.set(processes("game.exe")...)
	h.engine.tick()
	h.assertCommands(t, "start.bat")

	h.advance(7 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat", "init.bat")
}

func TestInitConditionRunningFiresOnlyWhenProcessPresent(t *testing.T) {
	w := watcher()
	w.InitCondition = config.InitIfRunning

	cfg := baseConfig(w)
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	h.advance(11 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "init.bat")
}

func TestInitConditionRunningSkippedWhenProcessAbsent(t *testing.T) {
	w := watcher()
	w.InitCondition = config.InitIfRunning

	cfg := baseConfig(w)
	cfg.InitDelaySeconds = 10

	h := newHarness(t, cfg)

	h.engine.tick()
	h.advance(11 * time.Second)
	h.engine.tick()
	h.assertCommands(t)

	// La fenetre est close : une apparition ulterieure ne rejoue pas l'init.
	h.prober.set(processes("game.exe")...)
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat")
}

func TestPerWatcherInitDelayOverridesGlobal(t *testing.T) {
	w := watcher()
	w.InitDelaySeconds = 30

	cfg := baseConfig(w)
	cfg.InitDelaySeconds = 5

	h := newHarness(t, cfg)
	h.engine.tick()

	h.advance(10 * time.Second)
	h.engine.tick()
	h.assertCommands(t) // le delai propre a la regle prime

	h.advance(25 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "init.bat")
}

func TestCommandLineFilter(t *testing.T) {
	w := watcher()
	w.ProcessName = "steam.exe"
	w.CmdFilter = "-bigpicture"
	w.InitScript = ""

	h := newHarness(t, baseConfig(w))
	h.prober.cmdlines = map[int32]string{
		1000: `"C:\Steam\steam.exe" -silent`,
	}
	h.prober.set(proc.Process{PID: 1000, Name: "steam.exe"})

	h.engine.tick()
	h.assertCommands(t) // le filtre n'est pas satisfait

	// Le meme executable relance avec l'argument attendu.
	h.prober.cmdlines[1001] = `"C:\Steam\steam.exe" -bigpicture`
	h.prober.set(
		proc.Process{PID: 1000, Name: "steam.exe"},
		proc.Process{PID: 1001, Name: "steam.exe"},
	)
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat")
}

func TestWindowTitleFilter(t *testing.T) {
	w := watcher()
	w.ProcessName = "notepad.exe"
	w.WindowTitle = "rapport"
	w.InitScript = ""

	h := newHarness(t, baseConfig(w))
	h.prober.set(proc.Process{PID: 400, Name: "notepad.exe"})
	h.prober.windows = []proc.Window{{PID: 400, Title: "Sans titre - Bloc-notes"}}

	h.engine.tick()
	h.assertCommands(t) // le processus est la, mais pas la bonne fenetre

	// L'utilisateur ouvre le document attendu.
	h.prober.windows = []proc.Window{{PID: 400, Title: "Rapport 2026.txt - Bloc-notes"}}
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat")

	// La fenetre est refermee alors que le processus reste actif.
	h.prober.windows = nil
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "start.bat", "stop.bat")
}

func TestWindowsNotEnumeratedWithoutTitleCriteria(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	h.engine.tick()

	if h.prober.windowCalls != 0 {
		t.Fatalf("%d enumeration(s) de fenetres alors qu'aucune regle n'en a besoin", h.prober.windowCalls)
	}
}

func TestWindowsEnumeratedOncePerCycle(t *testing.T) {
	w1 := watcher()
	w1.WindowTitle = "abc"
	w2 := watcher()
	w2.ID = "rule-002"
	w2.WindowTitle = "def"

	h := newHarness(t, baseConfig(w1, w2))
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	if h.prober.windowCalls != 1 {
		t.Fatalf("%d enumeration(s) pour un seul cycle et deux regles", h.prober.windowCalls)
	}
}

func TestDisabledWatcherIsIgnored(t *testing.T) {
	w := watcher()
	w.Enabled = false

	h := newHarness(t, baseConfig(w))
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	h.advance(60 * time.Second)
	h.engine.tick()

	h.assertCommands(t)
}

func TestMonitoringDisabledSuspendsEverything(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.MonitoringEnabled = false

	h := newHarness(t, cfg)
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	h.advance(60 * time.Second)
	h.engine.tick()

	h.assertCommands(t)
}

func TestReloadKeepsStateWhenTargetUnchanged(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))
	h.prober.set(processes("game.exe")...)

	h.engine.tick()
	h.assertCommands(t)

	// Modification du seul chemin de script : l'etat de detection doit etre
	// conserve, sinon la regle rejouerait un demarrage fantome.
	updated := watcher()
	updated.StopScript = "autre_stop.bat"
	h.engine.applyConfig(baseConfig(updated), false)

	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t)

	h.prober.set()
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "autre_stop.bat")
}

func TestReloadResetsStateWhenTargetChanges(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))
	h.prober.set(processes("game.exe")...)
	h.engine.tick()

	// Nouvelle cible : la regle repart d'un cycle de photographie silencieux.
	updated := watcher()
	updated.ProcessName = "autre.exe"
	h.engine.applyConfig(baseConfig(updated), false)

	h.prober.set(processes("autre.exe")...)
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t)

	h.prober.set()
	h.advance(2 * time.Second)
	h.engine.tick()
	h.assertCommands(t, "stop.bat")
}

func TestMissingScriptIsNotAnError(t *testing.T) {
	w := watcher()
	w.StartScript = ""

	h := newHarness(t, baseConfig(w))
	h.engine.tick()

	h.prober.set(processes("game.exe")...)
	h.advance(2 * time.Second)
	h.engine.tick()

	h.assertCommands(t)
	if !h.engine.byID["rule-001"].running {
		t.Fatal("la detection doit fonctionner meme sans script associe")
	}
}

func TestSnapshotReflectsState(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))
	h.prober.set(processes("game.exe", "game.exe")...)

	h.engine.tick()

	snap := h.engine.Snapshot()
	if len(snap.Statuses) != 1 {
		t.Fatalf("%d etats publies, attendu 1", len(snap.Statuses))
	}
	st := snap.Statuses[0]
	if !st.Running || st.Matches != 2 {
		t.Fatalf("etat publie incorrect : %+v", st)
	}
	if snap.RunningCount() != 1 || snap.ActiveCount() != 1 {
		t.Fatalf("compteurs incorrects : %+v", snap)
	}
}

func TestReconcileEventsFollowsConfig(t *testing.T) {
	src := &fakeEventSource{}
	cfg := baseConfig(watcher())
	cfg.DetectionMode = config.DetectEvents

	h := newHarness(t, cfg)
	h.engine.events = src

	h.engine.reconcileEvents()
	if len(src.subscribes) != 1 {
		t.Fatalf("%d souscription(s), attendu 1", len(src.subscribes))
	}
	if got := src.subscribes[0].ProcessNames; len(got) != 1 || got[0] != "game.exe" {
		t.Fatalf("noms transmis a la source = %v, attendu [game.exe]", got)
	}
	if len(src.subscribes[0].WindowTitles) != 0 {
		t.Fatal("aucune regle ne filtre sur un titre : aucun critere ne doit etre transmis")
	}
	if h.engine.tickerInterval() != rescanInterval {
		t.Fatalf("ticker = %s, attendu le balayage de securite %s", h.engine.tickerInterval(), rescanInterval)
	}

	// Une reconciliation sans changement ne resouscrit pas.
	h.engine.reconcileEvents()
	if len(src.subscribes) != 1 || src.unsubscribes != 0 {
		t.Fatalf("resouscription inutile : %d souscriptions, %d resiliations", len(src.subscribes), src.unsubscribes)
	}

	// L'ajout d'une regle a titre de fenetre etend la souscription.
	w := watcher()
	w.WindowTitle = "rapport"
	next := baseConfig(w)
	next.DetectionMode = config.DetectEvents
	h.engine.applyConfig(next, false)
	h.engine.reconcileEvents()
	if len(src.subscribes) != 2 {
		t.Fatalf("%d souscription(s), attendu 2", len(src.subscribes))
	}
	if got := src.subscribes[1].WindowTitles; len(got) != 1 || got[0] != "rapport" {
		t.Fatalf("criteres de titre transmis = %v, attendu [rapport]", got)
	}
	if src.unsubscribes != 1 {
		t.Fatalf("l'ancienne souscription devait etre resiliee, %d resiliation(s)", src.unsubscribes)
	}

	// Le retour a la scrutation resilie tout.
	back := baseConfig(watcher())
	h.engine.applyConfig(back, false)
	h.engine.reconcileEvents()
	if src.unsubscribes != 2 {
		t.Fatalf("retour scrutation : %d resiliation(s), attendu 2", src.unsubscribes)
	}
	if h.engine.tickerInterval() != h.engine.pollInterval() {
		t.Fatal("le ticker doit revenir a l'intervalle de scrutation")
	}
}

func TestReconcileEventsFallsBackWhenSubscribeFails(t *testing.T) {
	src := &fakeEventSource{err: context.DeadlineExceeded}
	cfg := baseConfig(watcher())
	cfg.DetectionMode = config.DetectEvents

	h := newHarness(t, cfg)
	h.engine.events = src
	h.engine.reconcileEvents()

	if h.engine.eventsActive {
		t.Fatal("la souscription a echoue : le moteur doit rester en scrutation")
	}
	if h.engine.tickerInterval() != h.engine.pollInterval() {
		t.Fatal("en echec de souscription, le ticker reste a l'intervalle de scrutation")
	}
}

func TestReconcileEventsWithoutSourceStaysOnPolling(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.DetectionMode = config.DetectEvents

	h := newHarness(t, cfg) // aucun EventSource injecte
	h.engine.reconcileEvents()

	if h.engine.eventsActive {
		t.Fatal("sans source, le mode evenements ne peut pas s'activer")
	}
}

func TestWakeRelevantFiltersOnWatchedNames(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))

	cases := map[string]bool{
		"game.exe":         true,
		"GAME.EXE":         true,
		`C:\jeux\game.exe`: true,
		"autre.exe":        false,
		"":                 true, // origine inconnue : toujours pertinent
		"svchost.exe":      false,
	}
	for name, want := range cases {
		if got := h.engine.wakeRelevant(name); got != want {
			t.Fatalf("wakeRelevant(%q) = %v, attendu %v", name, got, want)
		}
	}
}

func TestEventOptionsExcludeDisabledRules(t *testing.T) {
	enabled := watcher()
	disabled := watcher()
	disabled.ID = "rule-002"
	disabled.ProcessName = "autre.exe"
	disabled.WindowTitle = "rapport"
	disabled.Enabled = false

	h := newHarness(t, baseConfig(enabled, disabled))

	opts := h.engine.eventOptions()
	if len(opts.ProcessNames) != 1 || opts.ProcessNames[0] != "game.exe" {
		t.Fatalf("noms = %v, la regle desactivee ne doit pas y figurer", opts.ProcessNames)
	}
	if len(opts.WindowTitles) != 0 {
		t.Fatalf("titres = %v, la regle desactivee ne doit pas y figurer", opts.WindowTitles)
	}

	// Un nom sans extension est indexe sous ses deux formes : la source doit
	// les recevoir toutes les deux.
	short := watcher()
	short.ProcessName = "game"
	h.engine.applyConfig(baseConfig(short), false)
	opts = h.engine.eventOptions()
	if len(opts.ProcessNames) != 2 || opts.ProcessNames[0] != "game" || opts.ProcessNames[1] != "game.exe" {
		t.Fatalf("noms = %v, attendu [game game.exe]", opts.ProcessNames)
	}
}

func TestPollIntervalAcceptsHalfSecond(t *testing.T) {
	cfg := baseConfig(watcher())
	cfg.PollIntervalSeconds = 0.5

	h := newHarness(t, cfg)
	if got := h.engine.pollInterval(); got != 500*time.Millisecond {
		t.Fatalf("pollInterval = %s, attendu 500ms", got)
	}

	// Une valeur invalide retombe sur la valeur par defaut.
	cfg.PollIntervalSeconds = 0
	h = newHarness(t, cfg)
	if got := h.engine.pollInterval(); got != config.DefaultPollIntervalSeconds*time.Second {
		t.Fatalf("pollInterval = %s, attendu la valeur par defaut", got)
	}
}

func TestStartStopLifecycle(t *testing.T) {
	h := newHarness(t, baseConfig(watcher()))
	h.engine.Start(baseConfig(watcher()))

	// Les commandes doivent etre acceptees sans blocage.
	h.engine.TickNow()
	h.engine.SetConfig(baseConfig(watcher()))
	h.engine.Stop()

	// Un second arret ne doit pas paniquer.
	h.engine.Stop()
}
