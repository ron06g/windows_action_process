//go:build windows

package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"procwatch/internal/idealist"
	"procwatch/internal/platform"
	"procwatch/internal/webui"
)

// IdeaList : listes d'idees ouvertes depuis l'icone, dans une fenetre volante.
// Chaque fichier .md configure est un onglet.
//
// Les fichiers sont relus a chaque ouverture puis surveilles par une relecture
// legere tant que la fenetre est visible : au repos, rien ne tourne. Chaque
// modification est ecrite aussitot ; si le fichier a change ailleurs depuis
// la derniere lecture (autre poste, client de synchronisation, editeur),
// l'operation est rejouee sur sa derniere version.

const (
	ideaListKey     = "idealist"
	ideaWatchPeriod = 2 * time.Second
	// ideaReopenGuard : un clic sur l'icone qui suit de pres la fermeture de
	// la fenetre (perte du focus provoquee par ce meme clic) ne la rouvre pas.
	ideaReopenGuard = 500 * time.Millisecond
)

type ideaListState struct {
	files    map[string]*idealist.File
	closedAt time.Time
	lastTab  string
	stop     chan struct{}
	// pinned : fenetre epinglee ; editing : panneau d'edition ouvert. L'un
	// ou l'autre suspend la fermeture a la perte du focus.
	pinned, editing bool
	// folded : sections repliees, par fichier puis par titre. Garde ici et
	// non dans la page : la fenetre se ferme a chaque perte du focus. Vit le
	// temps de la session, rien n'est ecrit sur le disque.
	folded map[string]map[string]bool
	// created : sections creees depuis IdeaList, par fichier puis titre.
	// Affichees meme sans idee le temps de la session : une section creee
	// a la fin d'une autre a pu recevoir le texte libre qui suivait, et une
	// section de texte sans idee est cachee.
	created map[string]map[string]bool
}

// toggleIdeaList ouvre IdeaList, ou la ferme si elle est ouverte.
func (a *App) toggleIdeaList() {
	if w := a.web.Find(ideaListKey); w != nil {
		w.Close()
		return
	}
	if time.Since(a.idea.closedAt) < ideaReopenGuard {
		return
	}
	a.showIdeaList()
}

func (a *App) showIdeaList() {
	cfg := a.deps.Store.Config()
	if !cfg.IdeaList.Enabled {
		a.showOptionsTab("idealist")
		return
	}
	_, err := a.web.Open(webui.WindowSpec{
		Key:               ideaListKey,
		Title:             "IdeaList",
		Width:             400,
		Height:            640,
		Flyout:            true,
		CloseOnDeactivate: cfg.IdeaList.CloseOnBlur,
		Page:              "idealist.html",
		Handler:           a.ideaListHandler,
		OnReady:           func(*webui.Window) { a.startIdeaWatch() },
		OnClosed: func() {
			a.idea.closedAt = time.Now()
			a.stopIdeaWatch()
			a.idea.files = nil
			a.idea.pinned, a.idea.editing = false, false
		},
	})
	if err != nil {
		a.showWebError(err)
	}
}

// --------------------------------------------------------------- onglets

type ideaItem struct {
	Texte  string `json:"texte"`
	Fait   bool   `json:"fait"`
	Niveau int    `json:"niveau"`
	// Section : rang dans ideaTab.Sections, -1 avant le premier titre.
	Section int    `json:"section"`
	Note    string `json:"note,omitempty"`
	// Debut : premiere idee d'une liste, qui ne peut devenir sous-idee.
	Debut bool `json:"debut,omitempty"`
}

type ideaSection struct {
	Titre   string `json:"titre"`
	Niveau  int    `json:"niveau"`
	Visible bool   `json:"visible"`
	Repliee bool   `json:"repliee,omitempty"`
}

type ideaTab struct {
	Chemin   string        `json:"chemin"`
	Nom      string        `json:"nom"`
	Source   string        `json:"source"`
	Existe   bool          `json:"existe"`
	Idees    []ideaItem    `json:"idees"`
	Sections []ideaSection `json:"sections"`
	Faites   int           `json:"faites"`
	Total    int           `json:"total"`
	Erreur   string        `json:"erreur,omitempty"`
	Conflits []string      `json:"conflits,omitempty"`
}

// ideaFile rend le fichier en memoire, relu du disque si demande.
func (a *App) ideaFile(path string, reload bool) (*idealist.File, error) {
	if a.idea.files == nil {
		a.idea.files = map[string]*idealist.File{}
	}
	if f := a.idea.files[path]; f != nil && !reload {
		return f, nil
	}
	f, err := idealist.Read(path)
	if err != nil {
		delete(a.idea.files, path)
		return nil, err
	}
	a.idea.files[path] = f
	return f, nil
}

func (a *App) ideaTab(path string) ideaTab {
	t := ideaTab{
		Chemin:   path,
		Nom:      idealist.BaseName(path),
		Source:   idealist.Source(path, os.Getenv),
		Idees:    []ideaItem{},
		Sections: []ideaSection{},
	}
	_, statErr := os.Stat(path)
	t.Existe = statErr == nil

	f, err := a.ideaFile(path, false)
	if err != nil {
		t.Erreur = "Lecture impossible : " + err.Error()
		return t
	}
	t.Nom = idealist.DisplayName(f.Doc, path)
	for _, it := range f.Doc.Items {
		t.Idees = append(t.Idees, ideaItem{
			Texte: it.Text, Fait: it.Done, Niveau: it.Level,
			Section: it.Section, Note: it.Note, Debut: it.Start,
		})
	}
	folded := a.idea.folded[strings.ToLower(path)]
	created := a.idea.created[strings.ToLower(path)]
	for k, s := range f.Doc.Sections {
		t.Sections = append(t.Sections, ideaSection{Titre: s.Title, Niveau: s.Level, Visible: s.Shown, Repliee: folded[s.Title]})
		if !s.Shown && created[s.Title] {
			// Section creee ici : affichee, ses parents avec elle.
			t.Sections[k].Visible = true
			level := s.Level
			for p := k - 1; p >= 0 && level > 1; p-- {
				if t.Sections[p].Niveau < level {
					t.Sections[p].Visible = true
					level = t.Sections[p].Niveau
				}
			}
		}
	}
	t.Faites, t.Total = f.Doc.Counts()

	if entries, err := os.ReadDir(filepath.Dir(path)); err == nil {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Conflits = idealist.ConflictCopies(filepath.Base(path), names)
	}
	return t
}

// configuredListFile verifie qu'un chemin fait partie des fichiers
// configures : la page ne peut ecrire ni ouvrir que ceux-la.
func (a *App) configuredListFile(path string) error {
	for _, f := range a.deps.Store.Config().IdeaList.Files {
		if strings.EqualFold(f, path) {
			return nil
		}
	}
	return fmt.Errorf("fichier non configuré : « %s »", path)
}

// --------------------------------------------------------------- pont

func (a *App) ideaListHandler(w *webui.Window, method string, data json.RawMessage) (any, error) {
	switch method {
	case "idealist.lire":
		cfg := a.deps.Store.Config()
		tabs := make([]ideaTab, 0, len(cfg.IdeaList.Files))
		for _, p := range cfg.IdeaList.Files {
			_, _ = a.ideaFile(p, true)
			tabs = append(tabs, a.ideaTab(p))
		}
		return map[string]any{
			"onglets":    tabs,
			"actif":      a.idea.lastTab,
			"epinglable": cfg.IdeaList.CloseOnBlur,
		}, nil

	case "idealist.operation":
		var req struct {
			Chemin string      `json:"chemin"`
			Op     idealist.Op `json:"op"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, fmt.Errorf("opération illisible : %w", err)
		}
		if err := a.configuredListFile(req.Chemin); err != nil {
			return nil, err
		}
		return a.applyIdeaOp(req.Chemin, req.Op)

	case "idealist.epingler", "idealist.edition":
		var on bool
		if err := json.Unmarshal(data, &on); err != nil {
			return nil, err
		}
		if method == "idealist.epingler" {
			a.idea.pinned = on
		} else {
			a.idea.editing = on
		}
		a.applyIdeaCloseOnBlur(w)
		return nil, nil

	case "idealist.replier":
		var req struct {
			Chemin string   `json:"chemin"`
			Titres []string `json:"titres"`
			Replie bool     `json:"replie"`
		}
		if err := json.Unmarshal(data, &req); err != nil {
			return nil, err
		}
		if err := a.configuredListFile(req.Chemin); err != nil {
			return nil, err
		}
		if a.idea.folded == nil {
			a.idea.folded = map[string]map[string]bool{}
		}
		key := strings.ToLower(req.Chemin)
		if a.idea.folded[key] == nil {
			a.idea.folded[key] = map[string]bool{}
		}
		for _, t := range req.Titres {
			if req.Replie {
				a.idea.folded[key][t] = true
			} else {
				delete(a.idea.folded[key], t)
			}
		}
		return nil, nil

	case "idealist.ongletActif":
		var path string
		if err := json.Unmarshal(data, &path); err != nil {
			return nil, err
		}
		a.idea.lastTab = path
		return nil, nil

	case "idealist.options":
		a.mw.Synchronize(func() { a.showOptionsTab("idealist") })
		return nil, nil

	case "idealist.ouvrirFichier":
		var path string
		if err := json.Unmarshal(data, &path); err != nil {
			return nil, err
		}
		if err := a.configuredListFile(path); err != nil {
			return nil, err
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			return nil, fmt.Errorf("le fichier n'existe pas encore : il sera créé à la première idée")
		}
		a.mw.Synchronize(func() {
			if err := platform.OpenWithDefaultApp(path); err != nil {
				a.deps.Log.Warn("ouverture d'une liste IdeaList", "erreur", err)
			}
		})
		return nil, nil
	}
	return nil, fmt.Errorf("%w : %s", webui.ErrUnknownMethod, method)
}

// applyIdeaOp applique une operation au fichier et l'enregistre. Si le
// fichier a change sur le disque depuis la derniere lecture, l'operation est
// rejouee sur sa derniere version. Un echec (idee disparue entre-temps,
// ecriture impossible) n'est pas une erreur du pont : la page recoit l'onglet
// a jour et le message.
func (a *App) applyIdeaOp(path string, op idealist.Op) (any, error) {
	f, err := a.ideaFile(path, false)
	if err != nil {
		return map[string]any{"onglet": a.ideaTab(path), "erreur": err.Error()}, nil
	}
	replayed := false
	if f.Changed() {
		if f, err = a.ideaFile(path, true); err != nil {
			return map[string]any{"onglet": a.ideaTab(path), "erreur": err.Error()}, nil
		}
		replayed = true
	}

	res, err := f.Doc.Apply(op)
	if err != nil {
		_, _ = a.ideaFile(path, true)
		return map[string]any{"onglet": a.ideaTab(path), "erreur": err.Error()}, nil
	}
	if a.ideaExt != nil {
		// Annoncee avant d'ecrire : la surveillance ne la prendra pas pour
		// une modification exterieure.
		a.ideaExt.Expect(path, f.Doc.Bytes())
	}
	if err := f.Save(); err != nil {
		a.deps.Log.Warn("ecriture d'une liste IdeaList", "fichier", path, "erreur", err)
		_, _ = a.ideaFile(path, true)
		return map[string]any{"onglet": a.ideaTab(path), "erreur": "Écriture impossible : " + err.Error()}, nil
	}
	if replayed {
		a.deps.Log.Info("liste IdeaList modifiee ailleurs : operation rejouee", "fichier", path, "operation", op.Type)
	}
	if op.Type == "section" && res.Index >= 0 && res.Index < len(f.Doc.Sections) {
		if a.idea.created == nil {
			a.idea.created = map[string]map[string]bool{}
		}
		key := strings.ToLower(path)
		if a.idea.created[key] == nil {
			a.idea.created[key] = map[string]bool{}
		}
		a.idea.created[key][f.Doc.Sections[res.Index].Title] = true
	}
	return map[string]any{"onglet": a.ideaTab(path), "resultat": res, "rejoue": replayed}, nil
}

// --------------------------------------------------------------- surveillance

// startIdeaWatch relit les fichiers a intervalle tant que la fenetre est
// ouverte. Les clients de synchronisation (lecteur virtuel de Google Drive
// notamment) ne signalent pas toujours leurs ecritures : une relecture
// legere, limitee a la duree d'affichage, est le moyen sur.
func (a *App) startIdeaWatch() {
	a.stopIdeaWatch()
	stop := make(chan struct{})
	a.idea.stop = stop
	go func() {
		t := time.NewTicker(ideaWatchPeriod)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.mw.Synchronize(a.checkIdeaFiles)
			}
		}
	}()
}

func (a *App) stopIdeaWatch() {
	if a.idea.stop != nil {
		close(a.idea.stop)
		a.idea.stop = nil
	}
}

func (a *App) checkIdeaFiles() {
	w := a.web.Find(ideaListKey)
	if w == nil {
		return
	}
	for path, f := range a.idea.files {
		if !f.Changed() {
			continue
		}
		_, _ = a.ideaFile(path, true)
		_ = w.Emit("idealist.onglet", map[string]any{"onglet": a.ideaTab(path), "exterieur": true})
	}
}

// ideaListConfigChanged suit les changements de configuration : fermeture si
// IdeaList est desactivee, rechargement si ses fichiers ont change.
func (a *App) ideaListConfigChanged() {
	w := a.web.Find(ideaListKey)
	if w == nil {
		return
	}
	cfg := a.deps.Store.Config()
	if !cfg.IdeaList.Enabled {
		w.Close()
		return
	}
	a.applyIdeaCloseOnBlur(w)
	_ = w.Emit("idealist.recharger", nil)
}

// applyIdeaCloseOnBlur : la fenetre se ferme a la perte du focus si le
// reglage le demande, sauf epinglee ou pendant l'edition d'une idee dans le
// panneau (un clic ailleurs perdrait la saisie).
func (a *App) applyIdeaCloseOnBlur(w *webui.Window) {
	w.SetCloseOnDeactivate(a.deps.Store.Config().IdeaList.CloseOnBlur && !a.idea.pinned && !a.idea.editing)
}
