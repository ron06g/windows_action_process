package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultMaxConcurrent borne le nombre de scripts simultanes. La valeur est
// large : il s'agit d'un garde-fou contre un emballement, pas d'une file
// d'attente.
const DefaultMaxConcurrent = 32

// maxCapturedOutput limite la quantite de sortie conservee pour le journal.
const maxCapturedOutput = 8 * 1024

// waitDelay borne l'attente des tuyaux de sortie une fois le processus lance
// termine.
//
// Un script qui demarre un programme resident ("start /B MonOutil.exe") lui
// transmet par heritage les descripteurs de sortie standard. cmd.exe rend la
// main immediatement, mais le tuyau de capture reste ouvert tant que le
// resident vit : sans cette borne, cmd.Wait() n'aurait rendu son verdict qu'a
// la fermeture du programme lance, parfois des heures plus tard.
const waitDelay = 500 * time.Millisecond

// Spec decrit une execution demandee.
type Spec struct {
	// Key identifie la regle a l'origine de l'execution (pour le journal).
	Key string
	// Label est le libelle lisible, par exemple "Steam Big Picture / start".
	Label string
	// Command est la chaine brute saisie par l'utilisateur.
	Command string
	// WorkDir force le repertoire de travail (vide = repertoire du script).
	WorkDir string
	// Timeout borne la duree d'execution (0 = illimite).
	Timeout time.Duration
	// HideWindow masque la console des scripts .bat/.cmd/.ps1.
	HideWindow bool
	// OnDone, s'il est renseigne, recoit le resultat d'une execution lancee
	// par Run, apres sa journalisation. Appele depuis la goroutine de
	// l'execution.
	OnDone func(Result)
}

// Result decrit l'issue d'une execution.
type Result struct {
	Plan     Plan
	Started  time.Time
	Duration time.Duration
	ExitCode int
	Output   string
	Err      error
	// Detached indique que le script s'est termine en laissant derriere lui un
	// programme qui detient encore ses sorties standard. L'execution est
	// consideree reussie : c'est le comportement normal d'un script qui lance
	// un resident.
	Detached bool
}

// Succeeded indique une execution terminee avec le code de sortie 0.
func (r Result) Succeeded() bool { return r.Err == nil && r.ExitCode == 0 }

// Runner execute les scripts.
//
// Contrainte structurante du cahier des charges : la boucle de surveillance ne
// doit jamais etre bloquee par un script. Run() rend donc la main
// immediatement et tout se deroule dans une goroutine dediee.
type Runner struct {
	log       *slog.Logger
	resolver  *Resolver
	sem       chan struct{}
	wg        sync.WaitGroup
	inflight  atomic.Int32
	maxOutput int
}

// New construit un executeur. maxConcurrent <= 0 applique la valeur par defaut.
func New(log *slog.Logger, maxConcurrent int) *Runner {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if maxConcurrent <= 0 {
		maxConcurrent = DefaultMaxConcurrent
	}
	return &Runner{
		log:       log,
		resolver:  DefaultResolver(),
		sem:       make(chan struct{}, maxConcurrent),
		maxOutput: maxCapturedOutput,
	}
}

// SetResolver remplace la resolution des chemins (tests d'integration).
func (r *Runner) SetResolver(res *Resolver) {
	if res != nil {
		r.resolver = res
	}
}

// Inflight retourne le nombre de scripts en cours d'execution.
func (r *Runner) Inflight() int { return int(r.inflight.Load()) }

// Run lance un script sans attendre son issue. Le resultat est journalise.
func (r *Runner) Run(ctx context.Context, spec Spec) {
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		res := r.RunSync(ctx, spec)
		r.logResult(spec, res)
		if spec.OnDone != nil {
			spec.OnDone(res)
		}
	}()
}

// RunSync execute un script et attend sa fin. Utilise par le bouton "Tester"
// de l'interface, qui a besoin du compte rendu.
func (r *Runner) RunSync(ctx context.Context, spec Spec) Result {
	res := Result{Started: time.Now()}

	plan, err := r.resolver.BuildPlan(spec.Command, spec.WorkDir)
	if err != nil {
		res.Err = err
		res.Duration = time.Since(res.Started)
		return res
	}
	res.Plan = plan

	// Garde-fou de concurrence.
	select {
	case r.sem <- struct{}{}:
		defer func() { <-r.sem }()
	case <-ctx.Done():
		res.Err = ctx.Err()
		res.Duration = time.Since(res.Started)
		return res
	}

	if spec.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, spec.Timeout)
		defer cancel()
	}

	cmd := buildCmd(plan, spec.HideWindow)
	out := &limitedBuffer{max: r.maxOutput}
	cmd.Stdout = out
	cmd.Stderr = out
	// Sans WaitDelay, l'attente porte aussi sur la fermeture des tuyaux de
	// sortie, dont un programme resident lance par le script peut avoir herite.
	cmd.WaitDelay = waitDelay

	if err := cmd.Start(); err != nil {
		res.Err = fmt.Errorf("lancement impossible : %w", err)
		res.Duration = time.Since(res.Started)
		return res
	}

	r.inflight.Add(1)
	defer r.inflight.Add(-1)

	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	var runErr error
	select {
	case runErr = <-waitCh:
	case <-ctx.Done():
		// Seul le processus lance directement est arrete : ses eventuels
		// enfants sont volontairement epargnes, un script de demarrage ayant
		// justement pour role de lancer une application qui doit survivre.
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitCh
		runErr = fmt.Errorf("delai depasse (%s) : %w", spec.Timeout, ctx.Err())
	}

	res.Duration = time.Since(res.Started)
	res.Output = strings.TrimSpace(out.String())

	// Le processus lance s'est termine normalement, mais ses sorties sont
	// restees ouvertes : un programme resident en a herite. Cas nominal pour un
	// script de demarrage, pas une erreur.
	if errors.Is(runErr, exec.ErrWaitDelay) {
		res.Detached = true
		runErr = nil
	}

	var exitErr *exec.ExitError
	switch {
	case runErr == nil:
		res.ExitCode = 0
	case errors.As(runErr, &exitErr):
		res.ExitCode = exitErr.ExitCode()
		res.Err = fmt.Errorf("code de sortie %d", res.ExitCode)
	default:
		res.ExitCode = -1
		res.Err = runErr
	}

	return res
}

// Wait attend la fin des executions en cours, au plus pendant timeout.
// Retourne false si des scripts tournent encore : ils ne sont pas interrompus.
func (r *Runner) Wait(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (r *Runner) logResult(spec Spec, res Result) {
	attrs := []any{
		"regle", spec.Key,
		"action", spec.Label,
		"commande", spec.Command,
		"mode", res.Plan.Kind.String(),
		"duree", res.Duration.Round(time.Millisecond).String(),
	}
	if res.Output != "" {
		attrs = append(attrs, "sortie", firstLines(res.Output, 5))
	}
	if res.Detached {
		attrs = append(attrs, "resident", true)
	}

	switch {
	case res.Err != nil:
		attrs = append(attrs, "erreur", res.Err.Error())
		r.log.Error("script en echec", attrs...)
	default:
		r.log.Info("script execute", attrs...)
	}
}

func firstLines(s string, n int) string {
	lines := strings.Split(s, "\n")
	if len(lines) <= n {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(strings.Join(lines[:n], "\n")) + " [...]"
}

// limitedBuffer conserve les premiers octets ecrits et ignore le reste, sans
// jamais retourner d'erreur : un script bavard ne doit ni saturer la memoire
// ni echouer sur une ecriture.
type limitedBuffer struct {
	mu   sync.Mutex
	buf  []byte
	max  int
	over bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if remaining := b.max - len(b.buf); remaining > 0 {
		if len(p) <= remaining {
			b.buf = append(b.buf, p...)
		} else {
			b.buf = append(b.buf, p[:remaining]...)
			b.over = true
		}
	} else {
		b.over = true
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := string(b.buf)
	if b.over {
		s += "\n[sortie tronquee]"
	}
	return s
}
