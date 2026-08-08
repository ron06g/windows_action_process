//go:build windows

// Package procevents fournit la source d'evenements du mode "events" : le
// moteur n'est plus cadence par un ticker mais reveille par le systeme.
//
// Deux canaux d'ecoute independants :
//   - WMI (__InstanceCreationEvent / __InstanceDeletionEvent sur Win32_Process)
//     pour l'apparition et la disparition des processus. La granularite est
//     d'environ une seconde et le cout de la veille est porte par le service
//     WMI, partage par tout le systeme : ProcWatch lui-meme dort ;
//   - SetWinEventHook pour les fenetres (apparition, disparition, changement
//     de titre), installe uniquement quand une regle filtre sur un titre.
//
// La source n'analyse rien : elle transmet un signal de reveil au moteur, qui
// rejoue exactement la meme detection qu'en mode scrutation. Elle respecte le
// contrat de engine.EventSource : Subscribe echoue si l'ecoute des processus
// ne peut pas s'etablir ; l'ecoute des fenetres, complement dont l'absence est
// couverte par le balayage de securite, se degrade en simple avertissement.
package procevents

import (
	"fmt"
	"io"
	"log/slog"
	"sync"

	"procwatch/internal/engine"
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

	// Les deux sens (creation, disparition) sont deux requetes WMI distinctes :
	// le langage d'interrogation ne permet pas de les reunir. Chaque ecoute vit
	// sur sa propre goroutine a thread fixe, avec ses propres objets COM.
	queries := []string{wmiQueryCreation, wmiQueryDeletion}
	started := make([]chan error, len(queries))
	for i, q := range queries {
		ready := make(chan error, 1)
		started[i] = ready
		go watchWMI(s.log, q, ready, stop, wake)
	}
	for _, ready := range started {
		if err := <-ready; err != nil {
			close(stop)
			return fmt.Errorf("ecoute WMI des processus : %w", err)
		}
	}

	if opts.Windows {
		if err := startWinEventHooks(stop, wake); err != nil {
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
// survivre quelques secondes (attente WMI en cours) : elles ne signalent plus
// rien et se terminent d'elles-memes.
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
