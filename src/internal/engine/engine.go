// Package engine contient le moteur de surveillance : une boucle unique,
// pilotee par un ticker, qui compare l'inventaire des processus a la
// configuration et declenche les scripts sur transition d'etat.
//
// Regles de conception :
//   - une seule goroutine detient l'etat des regles ; toutes les commandes
//     exterieures passent par un canal, ce qui elimine les verrous sur le
//     chemin critique ;
//   - aucun appel bloquant dans la boucle : l'execution des scripts est
//     deleguee a l'executeur, qui rend la main immediatement ;
//   - l'inventaire et l'execution sont derriere des interfaces, ce qui rend le
//     moteur testable sans Windows.
package engine

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"procwatch/internal/config"
	"procwatch/internal/executor"
	"procwatch/internal/proc"
)

// ScriptRunner est la capacite d'execution attendue par le moteur.
// *executor.Runner la satisfait.
type ScriptRunner interface {
	Run(ctx context.Context, spec executor.Spec)
}

// Notifier affiche une bulle d'information a l'utilisateur.
type Notifier interface {
	Notify(title, message string)
}

// Deps regroupe les dependances injectees au moteur.
type Deps struct {
	Prober   proc.Prober
	Runner   ScriptRunner
	Log      *slog.Logger
	Notifier Notifier
	// Events est la source d'evenements du mode "events". Nil est accepte :
	// le moteur reste alors en scrutation, quel que soit le mode configure.
	Events EventSource
	// Now permet de simuler l'horloge dans les tests (nil = time.Now).
	Now func() time.Time
}

// Cadences du mode evenements.
const (
	// debounceDelay coalesce une rafale d'evenements en un seul cycle de
	// verification : dix processus lances d'un coup ne coutent qu'un tick.
	debounceDelay = 250 * time.Millisecond
	// rescanInterval est le balayage complet de securite : il rattrape un
	// evenement perdu (rafale ecretee, WMI momentanement muet) sans peser.
	rescanInterval = 30 * time.Second
)

// Engine est le moteur de surveillance.
type Engine struct {
	prober proc.Prober
	runner ScriptRunner
	log    *slog.Logger
	now    func() time.Time

	// Etat detenu exclusivement par la goroutine de boucle.
	cfg           config.Config
	order         []*watcherState
	byID          map[string]*watcherState
	index         map[string][]*watcherState
	lastListError string

	// Souscription aux evenements systeme (goroutine de boucle uniquement).
	events       EventSource
	eventsActive bool
	eventOpts    EventOptions
	eventsWarned bool

	enabled atomic.Bool
	started atomic.Bool

	mu       sync.RWMutex
	notifier Notifier
	snapshot Snapshot
	onChange func(Snapshot)

	cmdCh  chan command
	wakeCh chan string
	stopCh chan struct{}
	doneCh chan struct{}

	startOnce sync.Once
	stopOnce  sync.Once
}

// watcherState est l'etat interne d'une regle. Il n'est jamais serialise :
// la configuration reste une donnee pure.
type watcherState struct {
	cfg      config.Watcher
	matcher  *proc.Matcher
	matchErr string

	// primed passe a true apres le premier cycle : le moteur photographie
	// l'etat courant sans rien declencher.
	primed bool
	// running memorise la presence du processus au cycle precedent.
	running bool
	// matches est le nombre d'instances detectees au dernier cycle.
	matches int

	// initPending indique que la fenetre d'initialisation est encore ouverte.
	initPending  bool
	initDeadline time.Time

	lastEvent  string
	lastChange time.Time
}

type cmdKind int

const (
	cmdSetConfig cmdKind = iota
	cmdTick
	cmdFire
)

type command struct {
	kind      cmdKind
	cfg       config.Config
	watcherID string
	event     EventKind
	done      chan struct{}
}

// New construit un moteur arrete.
func New(deps Deps) *Engine {
	log := deps.Log
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Engine{
		prober:   deps.Prober,
		runner:   deps.Runner,
		log:      log,
		now:      nowFn,
		notifier: deps.Notifier,
		events:   deps.Events,
		byID:     map[string]*watcherState{},
		index:    map[string][]*watcherState{},
		cmdCh:    make(chan command),
		wakeCh:   make(chan string, 128),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
}

// SetNotifier branche l'afficheur de notifications. Appelable a tout moment :
// l'interface graphique n'existe pas encore a la construction du moteur.
func (e *Engine) SetNotifier(n Notifier) {
	e.mu.Lock()
	e.notifier = n
	e.mu.Unlock()
}

// OnChange enregistre l'observateur appele apres chaque cycle. Il est invoque
// depuis la goroutine du moteur : une interface graphique doit y republier le
// travail vers son propre fil (walk.Synchronize).
func (e *Engine) OnChange(fn func(Snapshot)) {
	e.mu.Lock()
	e.onChange = fn
	e.mu.Unlock()
}

// Start demarre la boucle de surveillance et arme les fenetres
// d'initialisation. Les appels suivants sont sans effet.
func (e *Engine) Start(cfg config.Config) {
	e.startOnce.Do(func() {
		e.started.Store(true)
		go e.loop(cfg)
	})
}

// Stop arrete la boucle et attend sa terminaison. Les scripts deja lances ne
// sont pas interrompus. Sans effet si le moteur n'a jamais demarre.
func (e *Engine) Stop() {
	if !e.started.Load() {
		return
	}
	e.stopOnce.Do(func() {
		close(e.stopCh)
	})
	<-e.doneCh
}

// SetConfig applique une nouvelle configuration a chaud.
func (e *Engine) SetConfig(cfg config.Config) {
	e.send(command{kind: cmdSetConfig, cfg: cfg.Clone()})
}

// TickNow force un cycle de verification immediat.
func (e *Engine) TickNow() {
	e.send(command{kind: cmdTick})
}

// Fire declenche manuellement le script d'une regle (menu "executer
// maintenant"), sans modifier l'etat de detection.
func (e *Engine) Fire(watcherID string, event EventKind) {
	e.send(command{kind: cmdFire, watcherID: watcherID, event: event})
}

// Enabled indique si la surveillance globale est active.
func (e *Engine) Enabled() bool { return e.enabled.Load() }

// Snapshot retourne le dernier etat publie.
func (e *Engine) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()
	s := e.snapshot
	s.Statuses = append([]Status(nil), e.snapshot.Statuses...)
	return s
}

// send transmet une commande a la boucle, sans blocage si le moteur est arrete.
func (e *Engine) send(c command) {
	if !e.started.Load() {
		return
	}
	select {
	case e.cmdCh <- c:
	case <-e.stopCh:
	case <-e.doneCh:
	}
}

// ---------------------------------------------------------------------------
// Boucle principale
// ---------------------------------------------------------------------------

func (e *Engine) loop(initial config.Config) {
	defer close(e.doneCh)
	defer e.dropEvents()

	e.applyConfig(initial, true)
	e.reconcileEvents()
	e.log.Info("moteur demarre",
		"regles", len(e.order),
		"mode", e.cfg.DetectionMode.Label(),
		"intervalle", e.tickerInterval().String(),
		"surveillance", e.enabled.Load())

	ticker := time.NewTicker(e.tickerInterval())
	defer ticker.Stop()

	// Anti-rafale du mode evenements : le premier reveil pertinent arme le
	// minuteur, les suivants sont absorbes jusqu'a son echeance.
	var debounce *time.Timer
	var debounceC <-chan time.Time
	defer func() {
		if debounce != nil {
			debounce.Stop()
		}
	}()

	// Premier cycle immediat : photographie de l'etat courant.
	e.tick()

	var initTimer *time.Timer
	var initC <-chan time.Time
	rearmInit := func() {
		if initTimer != nil {
			initTimer.Stop()
			initTimer = nil
			initC = nil
		}
		deadline, ok := e.earliestInitDeadline()
		if !ok {
			return
		}
		d := deadline.Sub(e.now())
		if d < 0 {
			d = 0
		}
		initTimer = time.NewTimer(d)
		initC = initTimer.C
	}
	rearmInit()
	defer func() {
		if initTimer != nil {
			initTimer.Stop()
		}
	}()

	for {
		select {
		case <-e.stopCh:
			e.log.Info("moteur arrete")
			return

		case <-ticker.C:
			e.tick()
			rearmInit()

		case <-initC:
			// Echeance d'une fenetre d'initialisation : un cycle supplementaire
			// est declenche meme si l'intervalle de scrutation est long.
			e.tick()
			rearmInit()

		case name := <-e.wakeCh:
			relevant := e.wakeRelevant(name)
			// La rafale est vidangee d'un coup : chaque evenement restant est
			// tout de meme confronte aux regles, un seul pertinent suffit.
			for drained := false; !drained; {
				select {
				case n := <-e.wakeCh:
					if e.wakeRelevant(n) {
						relevant = true
					}
				default:
					drained = true
				}
			}
			if relevant && debounceC == nil {
				debounce = time.NewTimer(debounceDelay)
				debounceC = debounce.C
			}

		case <-debounceC:
			debounceC = nil
			e.tick()
			rearmInit()

		case c := <-e.cmdCh:
			switch c.kind {
			case cmdSetConfig:
				previous := e.tickerInterval()
				e.applyConfig(c.cfg, false)
				e.reconcileEvents()
				if next := e.tickerInterval(); next != previous {
					ticker.Reset(next)
					e.log.Info("cadence de verification modifiee",
						"mode", e.cfg.DetectionMode.Label(), "intervalle", next.String())
				}
				e.tick()
				rearmInit()

			case cmdTick:
				e.tick()
				rearmInit()

			case cmdFire:
				if st, ok := e.byID[c.watcherID]; ok {
					e.fire(st, c.event, e.now(), true)
				}
			}
			if c.done != nil {
				close(c.done)
			}
		}
	}
}

// applyConfig reconstruit l'etat interne a partir d'une configuration.
//
// L'etat de detection d'une regle est conserve tant que ses criteres
// (processus + filtre) sont inchanges : modifier un chemin de script ne doit
// pas provoquer de faux declenchement. Toute autre situation repart d'un cycle
// de photographie silencieux.
func (e *Engine) applyConfig(cfg config.Config, initialStart bool) {
	previous := e.byID
	wasEnabled := e.enabled.Load()

	e.cfg = cfg
	e.enabled.Store(cfg.MonitoringEnabled)
	resyncAll := !wasEnabled && cfg.MonitoringEnabled

	e.order = make([]*watcherState, 0, len(cfg.Watchers))
	e.byID = make(map[string]*watcherState, len(cfg.Watchers))
	e.index = make(map[string][]*watcherState, len(cfg.Watchers))

	now := e.now()

	for _, w := range cfg.Watchers {
		st := &watcherState{cfg: w}

		matcher, err := proc.NewMatcher(proc.Criteria{
			ProcessName: w.ProcessName,
			CmdFilter:   w.CmdFilter,
			WindowTitle: w.WindowTitle,
		})
		if err != nil {
			st.matchErr = err.Error()
			e.log.Warn("regle ignoree : critere invalide",
				"regle", w.Name, "processus", w.ProcessName,
				"filtre", w.CmdFilter, "titre", w.WindowTitle, "erreur", err)
		} else {
			st.matcher = matcher
		}

		if old, ok := previous[w.ID]; ok {
			sameTarget := old.cfg.ProcessName == w.ProcessName &&
				old.cfg.CmdFilter == w.CmdFilter &&
				old.cfg.WindowTitle == w.WindowTitle
			enabledUnchanged := old.cfg.Enabled == w.Enabled
			if sameTarget && enabledUnchanged && !resyncAll {
				st.primed = old.primed
				st.running = old.running
				st.matches = old.matches
				st.lastEvent = old.lastEvent
				st.lastChange = old.lastChange
			}
			// La fenetre d'initialisation n'est jamais reouverte par un
			// rechargement : elle n'a de sens qu'au demarrage du logiciel.
			st.initPending = old.initPending
			st.initDeadline = old.initDeadline
		} else if initialStart && strings.TrimSpace(w.InitScript) != "" && w.Enabled {
			st.initPending = true
			st.initDeadline = now.Add(cfg.InitDelayFor(w))
		}

		e.order = append(e.order, st)
		e.byID[w.ID] = st
		if st.matcher != nil {
			for _, key := range st.matcher.Names() {
				e.index[key] = append(e.index[key], st)
			}
		}
	}

	if initialStart {
		for _, st := range e.order {
			if st.initPending {
				e.log.Info("fenetre d'initialisation armee",
					"regle", st.cfg.Name,
					"delai", cfg.InitDelayFor(st.cfg).String(),
					"condition", string(st.cfg.InitCondition.Normalized()))
			}
		}
	}
}

// pollInterval retourne la periode de scrutation effective. La borne basse
// protege time.NewTicker, qui panique pour une duree nulle ou negative : une
// configuration ecrite a la main ne doit jamais pouvoir faire tomber
// l'application.
func (e *Engine) pollInterval() time.Duration {
	if e.cfg.PollIntervalSeconds >= config.MinPollIntervalSeconds {
		return e.cfg.PollInterval()
	}
	return config.DefaultPollIntervalSeconds * time.Second
}

// tickerInterval retourne la periode du ticker de la boucle : la scrutation
// configuree, ou le balayage de securite quand les evenements font le travail.
func (e *Engine) tickerInterval() time.Duration {
	if e.eventsActive {
		return rescanInterval
	}
	return e.pollInterval()
}

// reconcileEvents aligne la souscription aux evenements systeme sur la
// configuration courante. Appelee depuis la goroutine de boucle uniquement.
// En cas d'echec de souscription, le moteur reste en scrutation : le mode
// evenements est une optimisation, jamais une condition de fonctionnement.
func (e *Engine) reconcileEvents() {
	want := e.cfg.DetectionMode.Normalized() == config.DetectEvents
	if want && e.events == nil {
		if !e.eventsWarned {
			e.log.Warn("mode evenements configure mais aucune source disponible ; scrutation conservee")
			e.eventsWarned = true
		}
		want = false
	}
	if !want {
		e.dropEvents()
		return
	}

	opts := e.eventOptions()
	if e.eventsActive && opts.equal(e.eventOpts) {
		return
	}

	e.dropEvents()
	if err := e.events.Subscribe(opts, e.wakeFromEvent); err != nil {
		e.log.Warn("souscription aux evenements impossible ; scrutation conservee", "erreur", err)
		return
	}
	e.eventsActive = true
	e.eventOpts = opts
	e.log.Info("souscription aux evenements systeme active",
		"processus", len(opts.ProcessNames),
		"titres", len(opts.WindowTitles),
		"balayage_de_securite", rescanInterval.String())
}

// eventOptions construit la couverture demandee a la source a partir des
// regles actives : les criteres eux-memes sont transmis pour que le filtrage
// ait lieu au plus pres du systeme. Les listes sont triees et dedoublonnees
// afin que la comparaison d'un rechargement a l'autre soit fiable.
func (e *Engine) eventOptions() EventOptions {
	var opts EventOptions
	for _, st := range e.order {
		if !st.cfg.Enabled || st.matcher == nil {
			continue
		}
		opts.ProcessNames = append(opts.ProcessNames, st.matcher.Names()...)
		if st.matcher.NeedsWindowTitle() {
			opts.WindowTitles = append(opts.WindowTitles, strings.TrimSpace(st.cfg.WindowTitle))
		}
	}
	slices.Sort(opts.ProcessNames)
	opts.ProcessNames = slices.Compact(opts.ProcessNames)
	slices.Sort(opts.WindowTitles)
	opts.WindowTitles = slices.Compact(opts.WindowTitles)
	return opts
}

// dropEvents resilie la souscription courante, si elle existe.
func (e *Engine) dropEvents() {
	if !e.eventsActive {
		return
	}
	e.events.Unsubscribe()
	e.eventsActive = false
}

// wakeFromEvent est le rappel remis a la source d'evenements. Il est invoque
// depuis ses goroutines : l'envoi est non bloquant, une rafale au-dela de la
// capacite du canal est simplement ecartee, le balayage de securite rattrapant
// un eventuel changement manque.
func (e *Engine) wakeFromEvent(name string) {
	select {
	case e.wakeCh <- name:
	default:
	}
}

// wakeRelevant confronte un reveil aux regles : un evenement de processus qui
// ne correspond a aucune regle ne merite pas un cycle. Un nom vide (evenement
// de fenetre, origine inconnue) est toujours pertinent.
func (e *Engine) wakeRelevant(name string) bool {
	if name == "" {
		return true
	}
	_, ok := e.index[proc.NormalizeName(name)]
	return ok
}

// earliestInitDeadline retourne la plus proche echeance d'initialisation.
func (e *Engine) earliestInitDeadline() (time.Time, bool) {
	var best time.Time
	found := false
	for _, st := range e.order {
		if !st.initPending {
			continue
		}
		if !found || st.initDeadline.Before(best) {
			best = st.initDeadline
			found = true
		}
	}
	return best, found
}

// tick execute un cycle complet de verification.
func (e *Engine) tick() {
	if !e.enabled.Load() {
		e.publish()
		return
	}

	now := e.now()

	processes, err := e.prober.List()
	if err != nil {
		e.lastListError = err.Error()
		e.log.Error("inventaire des processus impossible", "erreur", err)
		e.publish()
		return
	}
	e.lastListError = ""

	// Les fenetres ne sont enumerees que si au moins une regle active s'appuie
	// sur un titre : une seule passe suffit pour tout le cycle.
	var titles map[int32][]string
	if e.needsWindowTitles() {
		windows, err := e.prober.Windows()
		if err != nil {
			e.log.Warn("enumeration des fenetres impossible", "erreur", err)
		}
		titles = proc.TitlesByPID(windows)
	}

	for _, st := range e.order {
		st.matches = 0
	}

	for _, p := range processes {
		candidates := e.index[proc.NormalizeName(p.Name)]
		if len(candidates) == 0 {
			continue
		}
		for _, st := range candidates {
			if !st.cfg.Enabled || st.matcher == nil {
				continue
			}
			if st.matcher.NeedsCmdline() {
				// Une ligne de commande illisible (processus systeme ou
				// appartenant a un autre utilisateur) ne fait pas echouer le
				// cycle : la regle est simplement consideree non satisfaite.
				line, _ := e.prober.Cmdline(p.PID)
				if !st.matcher.MatchesCmdline(line) {
					continue
				}
			}
			if st.matcher.NeedsWindowTitle() && !st.matcher.MatchesTitles(titles[p.PID]) {
				continue
			}
			st.matches++
		}
	}

	for _, st := range e.order {
		e.evaluate(st, now)
	}

	e.publish()
}

// needsWindowTitles indique qu'au moins une regle active filtre sur un titre
// de fenetre.
func (e *Engine) needsWindowTitles() bool {
	for _, st := range e.order {
		if st.cfg.Enabled && st.matcher.NeedsWindowTitle() {
			return true
		}
	}
	return false
}

// evaluate applique la machine a etats d'une regle.
func (e *Engine) evaluate(st *watcherState, now time.Time) {
	if !st.cfg.Enabled || st.matcher == nil {
		return
	}

	matched := st.matches > 0
	cond := st.cfg.InitCondition.Normalized()
	// Seule la condition "absent" perd son objet des que le processus se
	// manifeste : les deux autres attendent l'echeance pour se prononcer.
	cancelInitOnDetection := cond == config.InitIfAbsent

	switch {
	case !st.primed:
		// Premier cycle : on enregistre l'etat sans rien declencher, sauf si
		// l'utilisateur a explicitement demande le contraire.
		st.primed = true
		st.running = matched
		if matched {
			if cancelInitOnDetection {
				st.initPending = false
			}
			if e.cfg.FireOnInitialState {
				e.fire(st, EventStart, now, false)
			} else {
				e.log.Debug("processus deja present au demarrage",
					"regle", st.cfg.Name, "instances", st.matches)
			}
		}

	case matched && !st.running:
		st.running = true
		if cancelInitOnDetection {
			st.initPending = false
		}
		e.fire(st, EventStart, now, false)

	case !matched && st.running:
		st.running = false
		e.fire(st, EventStop, now, false)
	}

	// Fenetre d'initialisation : a l'echeance, la condition choisie tranche,
	// une fois pour toutes.
	if st.initPending && !now.Before(st.initDeadline) {
		st.initPending = false
		if initConditionMet(cond, st.running) {
			e.fire(st, EventInit, now, false)
		} else {
			e.log.Debug("fenetre d'initialisation close sans declenchement",
				"regle", st.cfg.Name, "condition", string(cond), "en_cours", st.running)
		}
	}
}

// initConditionMet confronte la condition choisie a l'etat du processus au
// moment de l'echeance.
func initConditionMet(cond config.InitCondition, running bool) bool {
	switch cond {
	case config.InitAlways:
		return true
	case config.InitIfRunning:
		return running
	default:
		return !running
	}
}

// fire declenche le script correspondant a une transition.
func (e *Engine) fire(st *watcherState, kind EventKind, now time.Time, manual bool) {
	st.lastEvent = kind.String()
	st.lastChange = now

	script := strings.TrimSpace(kind.ScriptOf(st.cfg))
	if script == "" {
		e.log.Debug("transition sans script associe",
			"regle", st.cfg.Name, "evenement", kind.String())
		return
	}

	e.log.Info("declenchement",
		"regle", st.cfg.Name,
		"evenement", kind.String(),
		"processus", st.cfg.ProcessBaseName(),
		"instances", st.matches,
		"script", script,
		"manuel", manual)

	if e.runner != nil {
		e.runner.Run(context.Background(), executor.Spec{
			Key:        st.cfg.ID,
			Label:      st.cfg.Name + " / " + kind.String(),
			Command:    script,
			Timeout:    e.cfg.ScriptTimeout(),
			HideWindow: e.cfg.HideScriptWindows,
		})
	}

	e.notify(st, kind)
}

func (e *Engine) notify(st *watcherState, kind EventKind) {
	if !e.cfg.NotificationsEnabled {
		return
	}
	e.mu.RLock()
	n := e.notifier
	e.mu.RUnlock()
	if n == nil {
		return
	}

	var message string
	switch kind {
	case EventInit:
		switch st.cfg.InitCondition.Normalized() {
		case config.InitAlways:
			message = "Demarrage de ProcWatch : script d'initialisation lance."
		case config.InitIfRunning:
			message = st.cfg.ProcessBaseName() + " present au demarrage : script d'initialisation lance."
		default:
			message = st.cfg.ProcessBaseName() + " absent au demarrage : script d'initialisation lance."
		}
	case EventStart:
		message = st.cfg.ProcessBaseName() + " detecte : script de demarrage lance."
	case EventStop:
		message = st.cfg.ProcessBaseName() + " termine : script d'arret lance."
	}
	n.Notify(st.cfg.Name, message)
}

// publish met a disposition l'etat courant pour l'interface graphique.
func (e *Engine) publish() {
	snap := Snapshot{
		Enabled:   e.enabled.Load(),
		At:        e.now(),
		ListError: e.lastListError,
		Statuses:  make([]Status, 0, len(e.order)),
	}
	for _, st := range e.order {
		snap.Statuses = append(snap.Statuses, Status{
			ID:          st.cfg.ID,
			Name:        st.cfg.Name,
			Process:     st.cfg.ProcessBaseName(),
			Enabled:     st.cfg.Enabled,
			Running:     st.running,
			Matches:     st.matches,
			InitPending: st.initPending,
			LastEvent:   st.lastEvent,
			LastChange:  st.lastChange,
			Error:       st.matchErr,
		})
	}

	e.mu.Lock()
	e.snapshot = snap
	fn := e.onChange
	e.mu.Unlock()

	if fn != nil {
		fn(snap)
	}
}
