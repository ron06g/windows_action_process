//go:build windows

package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"procwatch/internal/appinfo"
	"procwatch/internal/config"
	"procwatch/internal/fileassoc"
	"procwatch/internal/hotkeys"
	"procwatch/internal/idealist"
	"procwatch/internal/options"
	"procwatch/internal/platform"
	"procwatch/internal/webui"
)

// Page d'options (fenetre web). La page lit et enregistre les reglages par
// le pont de messages ; l'enregistrement passe par le Store, comme toute
// modification de configuration. Le demarrage automatique, hors
// configuration, s'ecrit dans le registre (autostart.go).

const optionsKey = "options"

func (a *App) showOptions() { a.openOptions("options.html") }

// showOptionsTab ouvre les options sur un onglet donne (ou y bascule la
// fenetre deja ouverte).
func (a *App) showOptionsTab(tab string) {
	if w := a.web.Find(optionsKey); w != nil {
		_ = w.Emit("options.onglet", tab)
		w.Focus()
		return
	}
	a.openOptions("options.html#" + tab)
}

func (a *App) openOptions(page string) {
	_, err := a.web.Open(webui.WindowSpec{
		Key:           optionsKey,
		Title:         "Options — " + appinfo.Name,
		Width:         920,
		Height:        760,
		MinWidth:      760,
		MinHeight:     560,
		Page:          page,
		Handler:       a.optionsHandler,
		UnsavedPrompt: "Des modifications n'ont pas été enregistrées.\n\nFermer la fenêtre et les abandonner ?",
		OnClosed: func() {
			a.pushedState = ""
			// Fenetre fermee pendant la saisie d'une combinaison : les
			// raccourcis reprennent.
			a.suspendHotkeys(false)
		},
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
		cfg := a.deps.Store.Config()
		files := map[string]listFileInfo{}
		for _, p := range cfg.IdeaList.Files {
			files[p] = describeListFile(p)
		}
		return map[string]any{
			"fichiers": files,
			"info": map[string]string{
				"version":       appinfo.FullVersion(),
				"configuration": a.deps.Store.Path(),
				"journal":       a.deps.LogPath,
				"cache":         a.web.DataDir(),
				"runtime":       runtime,
			},
			"valeurs":        options.FromConfig(cfg, mode),
			"demarrage":      st,
			"etat":           a.liveState(),
			"raccourcisEtat": a.hkStatus,
			"associations":   associationStates(),
		}, nil

	case "options.association":
		return a.changeAssociation(w, data)

	case "raccourcis.tester":
		return a.testHotkey(data)

	case "raccourcis.suspendre":
		var on bool
		if err := json.Unmarshal(data, &on); err != nil {
			return nil, err
		}
		a.suspendHotkeys(on)
		return nil, nil

	case "options.choisirFichier":
		// Boite de dialogue modale : ouverte hors du rappel WebView2 en
		// cours ; le choix revient par un evenement.
		a.mw.Synchronize(func() {
			if path, ok := chooseListFile(w.Handle()); ok {
				_ = w.Emit("options.fichierChoisi", describeListFile(path))
			}
		})
		return nil, nil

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
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if req.Quoi == "journal" {
				return nil, fmt.Errorf("le journal n'existe pas encore : aucun message n'a été écrit (niveau « Désactivé » ?)")
			}
			return nil, fmt.Errorf("« %s » n'existe pas encore", path)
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

// testHotkey essaie une combinaison saisie dans la page. La page envoie les
// modificateurs tels que Windows les voit (AltGr = Ctrl+Alt) et le code de
// touche virtuelle de l'evenement clavier ; elle recoit la forme canonique,
// le nom de la touche et le verdict.
func (a *App) testHotkey(data json.RawMessage) (any, error) {
	var req struct {
		Ctrl  bool `json:"ctrl"`
		Alt   bool `json:"alt"`
		Shift bool `json:"shift"`
		Win   bool `json:"win"`
		VK    int  `json:"vk"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, fmt.Errorf("données illisibles : %w", err)
	}
	if req.VK <= 0 || req.VK > 0xFE {
		return nil, fmt.Errorf("touche non reconnue (code %d)", req.VK)
	}
	c := hotkeys.Combo{VK: uint16(req.VK)}
	for _, m := range []struct {
		on  bool
		bit uint32
	}{{req.Ctrl, hotkeys.ModCtrl}, {req.Alt, hotkeys.ModAlt}, {req.Shift, hotkeys.ModShift}, {req.Win, hotkeys.ModWin}} {
		if m.on {
			c.Mods |= m.bit
		}
	}

	res := map[string]any{
		"touches": c.String(),
		"touche":  hotkeys.DisplayKey(c.VK, hotkeys.KeyChar),
		"libre":   true,
	}
	switch err := a.hk.Test(c); {
	case errors.Is(err, hotkeys.ErrReplacesShell):
		res["avertissement"] = capitalize(err.Error())
	case err != nil:
		res["libre"] = false
		res["message"] = capitalize(err.Error())
	}
	return res, nil
}

func associationStates() map[string]fileassoc.State {
	st := map[string]fileassoc.State{}
	for _, g := range fileassoc.Groups {
		st[g.ID] = fileassoc.StateOf(g)
	}
	return st
}

// changeAssociation fait de ProcWatch l'application par defaut d'un type de
// fichier (ou ouvre la page des parametres ou Windows le fait confirmer),
// ou retire toutes ses inscriptions. Uniquement sur demande explicite de
// l'utilisateur : le registre n'est jamais modifie en silence.
func (a *App) changeAssociation(w *webui.Window, data json.RawMessage) (any, error) {
	var req struct {
		Groupe string `json:"groupe"`
		Action string `json:"action"`
	}
	if err := json.Unmarshal(data, &req); err != nil {
		return nil, err
	}
	exe := a.deps.ExePath
	if exe == "" {
		return nil, errors.New("emplacement de l'exécutable inconnu")
	}
	message := ""
	switch req.Action {
	case "retirer":
		if err := fileassoc.Unregister(exe); err != nil {
			return nil, err
		}
		message = "ProcWatch ne figure plus dans « Ouvrir avec »."
	case "defaut":
		g, ok := fileassoc.Find(req.Groupe)
		if !ok {
			return nil, fmt.Errorf("type de fichier inconnu : « %s »", req.Groupe)
		}
		direct, err := fileassoc.SetDefault(g, exe)
		if err != nil {
			return nil, err
		}
		if direct {
			message = "ProcWatch ouvre désormais les fichiers " + strings.Join(g.Exts, ", ") + "."
		} else {
			message = "Windows demande de confirmer le choix : sélectionnez ProcWatch dans la page qui s'ouvre."
			a.mw.Synchronize(func() {
				if err := platform.OpenWithDefaultApp(fileassoc.SettingsURI); err != nil {
					_ = platform.OpenWithDefaultApp("ms-settings:defaultapps")
				}
			})
		}
		a.deps.Log.Info("association de fichiers", "type", g.ID, "directe", direct)
	default:
		return nil, fmt.Errorf("action inconnue : « %s »", req.Action)
	}
	return map[string]any{"associations": associationStates(), "message": message}, nil
}

// suspendHotkeys suspend les raccourcis pendant la saisie d'une combinaison
// dans la page d'options, ou les retablit.
func (a *App) suspendHotkeys(on bool) {
	if a.hkSuspended == on {
		return
	}
	a.hkSuspended = on
	a.hk.Suspend(on)
}

// listFileInfo decrit un fichier d'IdeaList pour la page d'options.
type listFileInfo struct {
	Chemin string `json:"chemin"`
	Nom    string `json:"nom"`
	Source string `json:"source"`
	Existe bool   `json:"existe"`
}

func describeListFile(path string) listFileInfo {
	info := listFileInfo{Chemin: path, Nom: idealist.BaseName(path), Source: idealist.Source(path, os.Getenv)}
	if _, err := os.Stat(path); err == nil {
		info.Existe = true
		if f, err := idealist.Read(path); err == nil {
			info.Nom = idealist.DisplayName(f.Doc, path)
		}
	}
	return info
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
