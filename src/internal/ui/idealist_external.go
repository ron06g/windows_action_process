//go:build windows

package ui

import (
	"strings"
	"time"

	"procwatch/internal/config"
	"procwatch/internal/idealist"
)

// Fichiers de liste modifies hors d'IdeaList (autre poste via un dossier
// synchronise, editeur de texte, script) : une bulle le signale quand
// IdeaList est fermee. Ouverte, sa page l'affiche deja (bandeau) et se met
// a jour d'elle-meme.
//
// Cout au repos : la taille et la date de chaque fichier relues toutes les
// ideaExternalPeriod ; un fichier n'est lu que si elles ont change. Les
// notifications des clients de synchronisation ne sont pas fiables (lecteur
// virtuel de Google Drive) : la relecture l'est.

const ideaExternalPeriod = 10 * time.Second

// refreshIdeaExternal demarre, met a jour ou arrete la surveillance selon
// la configuration. Appelee sur le fil de l'interface.
func (a *App) refreshIdeaExternal(cfg config.Config) {
	il := cfg.IdeaList
	if !il.Enabled || !il.NotifyExternal || len(il.Files) == 0 || a.quitting {
		a.stopIdeaExternal()
		return
	}
	if a.ideaExt == nil {
		a.ideaExt = idealist.NewExternalWatch()
	}
	a.ideaExt.Track(il.Files)
	if a.ideaExtStop != nil {
		return
	}
	stop := make(chan struct{})
	a.ideaExtStop = stop
	w := a.ideaExt
	go func() {
		w.Check() // etat de reference, rien a signaler
		t := time.NewTicker(ideaExternalPeriod)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if changed := w.Check(); len(changed) > 0 {
					a.mw.Synchronize(func() { a.notifyIdeaChanged(changed) })
				}
			}
		}
	}()
}

func (a *App) stopIdeaExternal() {
	if a.ideaExtStop != nil {
		close(a.ideaExtStop)
		a.ideaExtStop = nil
	}
	a.ideaExt = nil
}

// notifyIdeaChanged affiche la bulle ; un clic ouvre IdeaList sur la
// premiere liste modifiee.
func (a *App) notifyIdeaChanged(paths []string) {
	cfg := a.deps.Store.Config()
	if !cfg.IdeaList.Enabled || !cfg.IdeaList.NotifyExternal || a.quitting {
		return
	}
	if a.web != nil && a.web.Find(ideaListKey) != nil {
		return
	}
	names := make([]string, len(paths))
	for i, p := range paths {
		names[i] = "« " + idealist.BaseName(p) + " »"
	}
	title, verb := "IdeaList : liste modifiee ailleurs", "a ete modifiee"
	if len(paths) > 1 {
		title, verb = "IdeaList : listes modifiees ailleurs", "ont ete modifiees"
	}
	a.deps.Log.Info("liste IdeaList modifiee hors d'IdeaList", "fichiers", strings.Join(paths, ", "))
	first := paths[0]
	a.balloon(title, strings.Join(names, ", ")+" "+verb+" hors d'IdeaList.\nCliquer pour ouvrir IdeaList.", func() {
		a.idea.lastTab = first
		a.showIdeaList()
	})
}
