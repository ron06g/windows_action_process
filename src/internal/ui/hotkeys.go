//go:build windows

package ui

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lxn/win"

	"procwatch/internal/appinfo"
	"procwatch/internal/config"
	"procwatch/internal/executor"
	"procwatch/internal/hotkeys"
)

// Raccourcis clavier globaux. L'enregistrement aupres de Windows vit dans le
// paquet hotkeys, sur son propre fil ; l'application decide de ce que fait
// chaque raccourci et presente les erreurs.

// hotkeyQuickFailure : une commande lancee par raccourci qui echoue aussi vite
// a vraisemblablement une faute de frappe, signalee par une bulle. Un
// programme qui se termine en erreur bien plus tard n'en declenche pas.
const hotkeyQuickFailure = 3 * time.Second

func (a *App) startHotkeys() {
	a.hk = hotkeys.NewManager(a.deps.Log, a.onHotkey, a.onHotkeyStatus, a.onHotkeyCaptured)
	a.hk.Apply(a.deps.Store.Config().Hotkeys)
}

// onHotkey est appele depuis le fil des raccourcis : rien n'y bloque.
func (a *App) onHotkey(h config.Hotkey) {
	name := hotkeys.Name(h)
	switch h.Kind {
	case config.HotkeyRun:
		a.deps.Runner.Run(context.Background(), executor.Spec{
			Key:        h.ID,
			Label:      "raccourci " + name,
			Command:    h.Command,
			HideWindow: a.deps.Store.Config().HideScriptWindows,
			// Pas de duree maximale : un raccourci lance le plus souvent un
			// programme que l'utilisateur veut garder ouvert.
			OnDone: func(res executor.Result) {
				if res.Err == nil || res.Duration > hotkeyQuickFailure {
					return
				}
				detail := fmt.Sprintf("La commande a échoué : %v.", res.Err)
				// Ni fichier ni programme du PATH : la commande est passee a
				// cmd.exe, qui echoue aussitot si elle n'existe pas.
				if res.Plan.Kind == executor.KindCmd && res.Plan.Target == "" {
					detail = fmt.Sprintf("Programme introuvable ou commande en erreur (%v) : vérifiez la commande dans les options.", res.Err)
				}
				a.notifyError("Raccourci "+name, detail)
			},
		})

	case config.HotkeyType:
		// La saisie attend que l'utilisateur relache les touches : hors du
		// fil des raccourcis.
		go func() {
			if err := a.hk.Type(h, time.Now()); err != nil {
				a.deps.Log.Warn("saisie par raccourci impossible", "raccourci", name, "erreur", err)
				a.notifyError("Raccourci "+name, capitalize(err.Error())+".")
			}
		}()

	case config.HotkeyAction:
		a.mw.Synchronize(func() { a.runAppAction(h.Action) })
	}
}

func (a *App) runAppAction(action config.AppAction) {
	switch action {
	case config.ActionIdeaList:
		// Ouverte mais passee en arriere-plan (epinglee) : elle revient au
		// premier plan au lieu de se fermer.
		if w := a.web.Find(ideaListKey); w != nil && win.GetForegroundWindow() != w.Handle() {
			w.Focus()
			return
		}
		a.toggleIdeaList()
	case config.ActionOptions:
		a.showOptions()
	case config.ActionMainWindow:
		a.showMainWindow()
	case config.ActionToggleMonitoring:
		a.toggleMonitoring()
		// Sans retour visible, l'utilisateur ne saurait pas dans quel etat il
		// a laisse la surveillance.
		state := "Surveillance suspendue"
		if a.deps.Store.Config().MonitoringEnabled {
			state = "Surveillance reprise"
		}
		a.balloon(appinfo.Name, state, nil)
	}
}

// onHotkeyStatus recoit l'etat d'enregistrement des raccourcis (fil des
// raccourcis, ou appelant de Apply).
func (a *App) onHotkeyStatus(st map[string]hotkeys.Status) {
	a.mw.Synchronize(func() {
		cfg := a.deps.Store.Config()
		var fresh []string
		for _, h := range cfg.Hotkeys.Items {
			if s, ok := st[h.ID]; ok && s.Etat == "erreur" && a.hkStatus[h.ID].Etat != "erreur" {
				fresh = append(fresh, hotkeys.Name(h)+" : "+s.Texte)
			}
		}
		a.hkStatus = st

		if w := a.web.Find(optionsKey); w != nil {
			// La page affiche l'erreur sur la ligne du raccourci.
			_ = w.Emit("options.raccourcisEtat", st)
			return
		}
		switch {
		case len(fresh) == 1:
			a.notifyError("Raccourci indisponible", capitalize(fresh[0])+".")
		case len(fresh) > 1:
			a.notifyError("Raccourcis indisponibles",
				fmt.Sprintf("%d raccourcis n'ont pas pu être activés : voir Options, onglet Raccourcis.", len(fresh)))
		}
	})
}

// onHotkeyCaptured transmet a la page d'options une combinaison qui ne lui
// serait pas parvenue (Win+chiffre, avalee par l'Explorateur).
func (a *App) onHotkeyCaptured(k hotkeys.CapturedKey) {
	a.mw.Synchronize(func() {
		if w := a.web.Find(optionsKey); w != nil && a.hkSuspended {
			_ = w.Emit("raccourcis.touche", k)
		}
	})
}

// notifyError affiche une bulle d'erreur, depuis n'importe quel fil. Elle ne
// depend pas du reglage des notifications, qui concerne les scripts des
// regles : c'est la seule reponse a une action de l'utilisateur.
func (a *App) notifyError(title, message string) {
	a.mw.Synchronize(func() {
		if a.ni != nil {
			// Un clic sur cette bulle ne doit pas declencher l'action d'une
			// bulle precedente.
			a.balloonClick = nil
			_ = a.ni.ShowError(title, truncate(message, 250))
		}
	})
}

// hotkeyHint rend la combinaison du premier raccourci actif qui declenche
// une action de ProcWatch, pour l'afficher dans le menu de l'icone.
func hotkeyHint(cfg config.Config, action config.AppAction) string {
	if !cfg.Hotkeys.Enabled {
		return ""
	}
	for _, h := range cfg.Hotkeys.Items {
		if h.Enabled && h.Kind == config.HotkeyAction && h.Action == action {
			// "&" introduirait une lettre soulignee dans le menu.
			return strings.ReplaceAll(hotkeys.Name(h), "&", "&&")
		}
	}
	return ""
}

// menuText ajoute a un libelle de menu le rappel de son raccourci, aligne a
// droite par Windows apres la tabulation.
func menuText(base, hint string) string {
	if hint == "" {
		return base
	}
	return base + "\t" + hint
}

// capitalize met une majuscule a un message d'erreur, ecrit en minuscule
// pour pouvoir etre enchaine a un autre.
func capitalize(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}
