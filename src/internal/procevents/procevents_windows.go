//go:build windows

// Package procevents fournit la source d'evenements du mode "events" : le
// moteur n'est plus cadence par un ticker mais reveille par le systeme.
//
// Deux canaux d'ecoute independants, filtres a la source par les criteres des
// regles actives afin qu'un systeme au repos ne reveille jamais ProcWatch :
//   - WMI (__InstanceCreationEvent / __InstanceDeletionEvent sur Win32_Process)
//     pour les processus, la requete WQL etant restreinte aux noms surveilles.
//     La granularite est d'environ une seconde et le cout de la veille est
//     porte par le service WMI, partage par tout le systeme ;
//   - SetWinEventHook pour les fenetres, installe uniquement quand une regle
//     filtre sur un titre. Le rappel confronte le titre de la fenetre aux
//     criteres et ne reveille le moteur que lorsqu'une fenetre se met a
//     correspondre ou cesse de correspondre.
//
// La source n'analyse rien au-dela de ce filtrage : elle transmet un signal
// de reveil au moteur, qui rejoue exactement la meme detection qu'en mode
// scrutation. Elle respecte le contrat de engine.EventSource : Subscribe
// echoue si l'ecoute des processus ne peut pas s'etablir ; l'ecoute des
// fenetres, complement dont l'absence est couverte par le balayage de
// securite, se degrade en simple avertissement.
package procevents

import (
	"fmt"
	"io"
	"log/slog"
	"sync"

	"procwatch/internal/engine"
	"procwatch/internal/proc"
)

// Source implemente engine.EventSource.
type Source struct {
	log *slog.Logger

	mu     sync.Mutex
	stopCh chan struct{}
	active bool
}

// New construit une source inactive.
func New(log *slog.Logger) *Source {
	if log == nil {
		log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Source{log: log}
}

// Subscribe demarre l'ecoute. Une souscription deja active est resiliee
// d'abord : la derniere demande fait foi.
func (s *Source) Subscribe(opts engine.EventOptions, wake func(string)) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.unsubscribeLocked()

	stop := make(chan struct{})

	// Aucune regle active : rien a ecouter. La souscription reste valable au
	// sens du moteur, dont le balayage de securite suffit largement.
	if len(opts.ProcessNames) == 0 {
		s.stopCh = stop
		s.active = true
		return nil
	}

	// Une seule souscription WMI couvre apparitions et disparitions : chaque
	// requete WITHIN consomme une instruction de scrutation dans un quota par
	// utilisateur (environ 5 Mo, partages avec tout autre outil WMI) et une
	// enumeration de Win32_Process par seconde dans le service WMI. Les
	// evenements de modification, egalement couverts par la requete, sont
	// ecartes a la reception ; y renoncer par un predicat __Class rendait la
	// souscription muette (constate en reel).
	ready := make(chan error, 1)
	go watchWMI(s.log, wmiProcessQuery(opts.ProcessNames), ready, stop, wake)
	if err := <-ready; err != nil {
		close(stop)
		return fmt.Errorf("ecoute WMI des processus : %w", err)
	}

	if filters := compileTitleFilters(s.log, opts.WindowTitles); len(filters) > 0 {
		if err := startWinEventHooks(stop, filters, wake); err != nil {
			// Sans hooks, les changements de titre ne sont vus qu'au balayage
			// de securite : degradation acceptable, pas une cause d'echec.
			s.log.Warn("ecoute des fenetres indisponible ; "+
				"les regles a titre de fenetre dependront du balayage de securite", "erreur", err)
		}
	}

	s.stopCh = stop
	s.active = true
	return nil
}

// Unsubscribe arrete l'ecoute. Idempotent. Les goroutines d'ecoute peuvent
// survivre le temps d'une attente WMI en cours : elles ne signalent plus rien
// et se terminent d'elles-memes.
func (s *Source) Unsubscribe() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsubscribeLocked()
}

func (s *Source) unsubscribeLocked() {
	if !s.active {
		return
	}
	close(s.stopCh)
	s.stopCh = nil
	s.active = false
}

// compileTitleFilters compile les criteres de titre avec exactement les memes
// regles que le moteur (proc.TextFilter). Un critere invalide est ignore : le
// moteur l'a deja signale et la regle correspondante est inerte.
func compileTitleFilters(log *slog.Logger, criteria []string) []proc.TextFilter {
	out := make([]proc.TextFilter, 0, len(criteria))
	for _, c := range criteria {
		f, err := proc.NewTextFilter(c)
		if err != nil {
			log.Debug("critere de titre ignore par la source d'evenements", "critere", c, "erreur", err)
			continue
		}
		if f.Active() {
			out = append(out, f)
		}
	}
	return out
}
