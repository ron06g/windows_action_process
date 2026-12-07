//go:build windows

package ui

import (
	"fmt"
	"time"

	"github.com/lxn/walk"

	"procwatch/internal/appinfo"
)

// Bulles de demarrage et de fermeture de ProcWatch, et action d'un clic sur
// une bulle.

const (
	// exitNotifyDelay : la bulle de fermeture disparait avec l'icone de la
	// zone de notification. Tout s'arrete aussitot, sauf l'icone, retiree
	// une fois la bulle lue.
	exitNotifyDelay = 3 * time.Second
	// balloonClickTTL : au-dela, un clic ne vise plus la bulle d'origine.
	balloonClickTTL = 30 * time.Second
)

// balloon affiche une bulle d'information ; onClick (facultatif) est
// l'action d'un clic sur elle. Toute nouvelle bulle remplace l'action de la
// precedente.
func (a *App) balloon(title, message string, onClick func()) {
	if a.ni == nil {
		return
	}
	a.balloonClick, a.balloonAt = onClick, time.Now()
	_ = a.ni.ShowInfo(title, message)
}

func (a *App) balloonClicked() {
	fn := a.balloonClick
	a.balloonClick = nil
	if fn != nil && time.Since(a.balloonAt) < balloonClickTTL {
		fn()
	}
}

// notifyStarted annonce le demarrage : etat de la surveillance, regles
// actives, mode de detection.
func (a *App) notifyStarted() {
	cfg := a.deps.Store.Config()
	if !cfg.NotifyLifecycle || a.deps.WebSelfTest > 0 {
		return
	}
	active := 0
	for _, w := range cfg.Watchers {
		if w.Enabled {
			active++
		}
	}
	state := "suspendue"
	if cfg.MonitoringEnabled {
		state = "active"
	}
	a.balloon(appinfo.Name+" a demarre",
		fmt.Sprintf("Surveillance %s : %d regle(s) active(s), detection par %s.", state, active, detectionSummary(cfg)), nil)
}

// quit ferme ProcWatch (menu Quitter). Avec la bulle de fermeture, fenetres,
// moteur et surveillance s'arretent aussitot ; seule l'icone reste le temps
// que la bulle soit lue.
func (a *App) quit() {
	if a.quitting {
		return
	}
	a.deps.Log.Info("fermeture demandee par l'utilisateur")
	a.quitting = true
	if !a.deps.Store.Config().NotifyLifecycle || a.ni == nil {
		walk.App().Exit(0)
		return
	}
	a.balloon(appinfo.Name+" est ferme", "La surveillance des processus est arretee.", nil)
	_ = a.ni.SetToolTip(appinfo.Name + " - fermeture...")
	if menu := a.ni.ContextMenu(); menu != nil {
		for i := 0; i < menu.Actions().Len(); i++ {
			_ = menu.Actions().At(i).SetEnabled(false)
		}
	}
	a.mw.SetVisible(false)
	if a.web != nil {
		a.web.CloseAll()
	}
	a.stopIdeaExternal()
	if a.deps.Engine != nil {
		// Stop attend la fin de la boucle du moteur : hors du fil de
		// l'interface. Le second appel, a la sortie, rend la main aussitot.
		go a.deps.Engine.Stop()
	}
	time.AfterFunc(exitNotifyDelay, func() {
		a.mw.Synchronize(func() { walk.App().Exit(0) })
	})
}
