//go:build windows

package ui

import (
	"encoding/json"
	"fmt"

	"procwatch/internal/appinfo"
	"procwatch/internal/config"
	"procwatch/internal/options"
	"procwatch/internal/platform"
	"procwatch/internal/webui"
)

// Page d'options (fenetre web). La page lit et enregistre les reglages par
// le pont de messages ; l'enregistrement passe par le Store, comme toute
// modification de configuration. Le demarrage automatique, hors
// configuration, s'ecrit dans le registre (autostart.go).

const optionsKey = "options"

func (a *App) showOptions() {
	_, err := a.web.Open(webui.WindowSpec{
		Key:           optionsKey,
		Title:         "Options — " + appinfo.Name,
		Width:         920,
		Height:        760,
		MinWidth:      760,
		MinHeight:     560,
		Page:          "options.html",
		Handler:       a.optionsHandler,
		UnsavedPrompt: "Des modifications n'ont pas été enregistrées.\n\nFermer la fenêtre et les abandonner ?",
		OnClosed:      func() { a.pushedState = "" },
	})
	if err != nil {
		a.showWebError(err)
	}
}

func (a *App) optionsHandler(w *webui.Window, method string, data json.RawMessage) (any, error) {
	switch method {
	case "options.lire":
		runtime, _ := a.web.RuntimeVersion()
		mode, st := a.autostartState()
		return map[string]any{
			"info": map[string]string{
				"version":       appinfo.FullVersion(),
				"configuration": a.deps.Store.Path(),
				"journal":       a.deps.LogPath,
				"cache":         a.web.DataDir(),
				"runtime":       runtime,
			},
			"valeurs":   options.FromConfig(a.deps.Store.Config(), mode),
			"demarrage": st,
			"etat":      a.liveState(),
		}, nil

	case "options.enregistrer":
		return a.saveOptions(data)

	case "options.reinscrire":
		mode, st := a.autostartState()
		if mode != options.AutostartNone {
			_, st = a.setAutostart(mode, a.reportAutostart)
		}
		return map[string]any{"demarrage": st}, nil

	case "options.ouvrir":
		var req struct {
			Quoi string `json:"quoi"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		path := map[string]string{
			"configuration": a.deps.Store.Path(),
			"journal":       a.deps.LogPath,
			"cache":         a.web.DataDir(),
		}[req.Quoi]
		if path == "" {
			return nil, fmt.Errorf("emplacement inconnu ou inactif : « %s »", req.Quoi)
		}
		// L'ouverture passe par le shell : elle est differee hors du rappel
		// WebView2 en cours.
		a.mw.Synchronize(func() {
			if err := platform.OpenWithDefaultApp(path); err != nil {
				_ = w.Emit("options.message", map[string]string{"etat": "erreur", "texte": err.Error()})
			}
		})
		return nil, nil
	}
	return nil, fmt.Errorf("%w : %s", webui.ErrUnknownMethod, method)
}

// saveOptions applique les reglages modifies : configuration par le Store
// (valide, ecrit, diffuse au moteur), puis demarrage automatique.
func (a *App) saveOptions(data json.RawMessage) (any, error) {
	var p options.Patch
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("données illisibles : %w", err)
	}
	if err := p.ValidateAutostart(); err != nil {
		return nil, err
	}
	if p.TouchesConfig() {
		if err := a.deps.Store.Update(p.Apply); err != nil {
			return nil, err
		}
	}

	mode, st := a.autostartState()
	if p.Demarrage != nil && *p.Demarrage != mode {
		mode, st = a.setAutostart(*p.Demarrage, a.reportAutostart)
	}

	a.deps.Log.Info("options enregistrees", "demarrage", string(mode), "configuration", p.TouchesConfig())
	return map[string]any{
		"valeurs":   options.FromConfig(a.deps.Store.Config(), mode),
		"demarrage": st,
	}, nil
}

// reportAutostart transmet a la page le resultat d'une elevation. Si la page
// a ete fermee entre-temps, un echec reste signale par une boite de dialogue.
func (a *App) reportAutostart(mode options.Autostart, st options.AutostartStatus) {
	if w := a.web.Find(optionsKey); w != nil {
		if w.Emit("options.demarrage", map[string]any{"valeur": mode, "statut": st}) == nil {
			return
		}
	}
	if st.Etat == "erreur" || st.Etat == "attention" {
		showWarning(a.mw, "Démarrage automatique", st.Texte)
	}
}

// liveState est l'etat de la surveillance affiche dans l'en-tete de la page.
type liveState struct {
	Etat  string `json:"etat"` // ok, attention, erreur
	Texte string `json:"texte"`
}

func (a *App) liveState() liveState {
	var enabled bool
	var active int
	var listErr string
	if a.hasSnapshot {
		enabled, active, listErr = a.lastSnapshot.Enabled, a.lastSnapshot.ActiveCount(), a.lastSnapshot.ListError
	} else {
		cfg := a.deps.Store.Config()
		enabled = cfg.MonitoringEnabled
		for _, w := range cfg.Watchers {
			if w.Enabled {
				active++
			}
		}
	}

	switch {
	case !enabled:
		return liveState{"attention", "Surveillance suspendue"}
	case listErr != "":
		return liveState{"erreur", "Erreur de lecture des processus"}
	case active == 0:
		return liveState{"ok", "Surveillance active · aucune règle"}
	case active == 1:
		return liveState{"ok", "Surveillance active · 1 règle"}
	default:
		return liveState{"ok", fmt.Sprintf("Surveillance active · %d règles", active)}
	}
}

// pushLiveState met a jour l'en-tete de la page ouverte, si l'etat a change.
func (a *App) pushLiveState() {
	w := a.web.Find(optionsKey)
	if w == nil {
		return
	}
	st := a.liveState()
	key := st.Etat + "|" + st.Texte
	if key == a.pushedState {
		return
	}
	if w.Emit("options.etat", st) == nil {
		a.pushedState = key
	}
}

// pushOptionsConfig transmet a la page une configuration modifiee ailleurs
// (fenetre principale, rechargement du fichier). Le demarrage automatique,
// hors configuration, n'en fait pas partie : la page l'ignore.
func (a *App) pushOptionsConfig(cfg config.Config) {
	if w := a.web.Find(optionsKey); w != nil {
		_ = w.Emit("options.configuration", options.FromConfig(cfg, ""))
	}
}
