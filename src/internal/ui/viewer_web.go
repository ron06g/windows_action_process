//go:build windows

package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"procwatch/assets"
	"procwatch/internal/appinfo"
	"procwatch/internal/platform"
	"procwatch/internal/viewer"
	"procwatch/internal/webui"
)

// Visionneuses : une fenetre web par fichier (Markdown, JSON, texte, NFO).
// La logique vit dans le paquet viewer (Session) ; ici, l'ouverture des
// fenetres et la surveillance des fichiers : tant qu'au moins une
// visionneuse est ouverte, les attributs des fichiers sont relus toutes les
// 2 s ; au repos, rien.

const viewerWatchPeriod = 2 * time.Second

// Une seule position et une seule taille pour toutes les visionneuses, quel
// que soit leur type : la derniere fermee donne celles de la suivante.
const (
	viewerPlacementName = "visionneuses"
	windowStateFile     = "etat_fenetres.json"
)

type viewerState struct {
	s *viewer.Session
	// notified : changement sur le disque deja signale a la page.
	notified bool
}

type viewersState struct {
	open map[string]*viewerState
	stop chan struct{}
	// placements : fichier d'etat des fenetres, a cote de la configuration.
	placements *webui.PlacementStore
}

func viewerKey(path string) string { return "viewer:" + strings.ToLower(path) }

// viewerIcon rend l'icone d'une visionneuse : celle de son type de fichier,
// la meme que dans l'explorateur.
func viewerIcon(k viewer.Kind) int {
	switch k {
	case viewer.Markdown:
		return assets.IconMarkdown
	case viewer.JSON:
		return assets.IconJSON
	case viewer.NFO:
		return assets.IconNFO
	}
	return assets.IconText
}

func (a *App) windowPlacements() *webui.PlacementStore {
	if a.viewers.placements == nil {
		a.viewers.placements = webui.NewPlacementStore(filepath.Join(filepath.Dir(a.deps.Store.Path()), windowStateFile))
	}
	return a.viewers.placements
}

// showViewerDialog demande un fichier puis l'ouvre.
func (a *App) showViewerDialog() {
	if path, ok := chooseViewerFile(a.mw.Handle()); ok {
		a.openViewer(path)
	}
}

// openViewer ouvre un fichier dans sa visionneuse, ou ramene au premier plan
// la fenetre qui l'affiche deja.
func (a *App) openViewer(path string) {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	key := viewerKey(path)
	if w := a.web.Find(key); w != nil {
		w.Focus()
		return
	}
	s, err := viewer.NewSession(path, a.deps.Store.Config().Viewers)
	if err != nil {
		showError(a.mw, "Ouverture impossible", err)
		return
	}
	s.Settings = func() viewer.Settings { return viewer.SettingsFrom(a.deps.Store.Config().Viewers) }
	// Nouvelle fenetre ou editeur externe : hors du rappel WebView2 en cours.
	s.OpenLink = func(p string) { a.mw.Synchronize(func() { a.openViewer(p) }) }
	st := &viewerState{s: s}
	if a.viewers.open == nil {
		a.viewers.open = map[string]*viewerState{}
	}

	name := filepath.Base(path)
	var placement *webui.Placement
	if p, ok := a.windowPlacements().Get(viewerPlacementName); ok {
		placement = &p
	}
	var win *webui.Window
	s.Edit = func(p string) {
		a.mw.Synchronize(func() {
			if err := platform.EditFile(p); err != nil && win != nil {
				_ = win.Emit("viewer.erreur", err.Error())
			}
		})
	}
	win, err = a.web.Open(webui.WindowSpec{
		Key:       key,
		Title:     name + " — " + s.Doc.Kind.Label() + " · " + appinfo.Name,
		Width:     1180,
		Height:    780,
		MinWidth:  640,
		MinHeight: 420,
		Icon:      viewerIcon(s.Doc.Kind),
		Placement: placement,
		OnPlacement: func(p webui.Placement) {
			if err := a.windowPlacements().Set(viewerPlacementName, p); err != nil {
				a.deps.Log.Warn("memorisation de la position des visionneuses", "erreur", err)
			}
		},
		Page: "viewer.html",
		Handler: func(_ *webui.Window, method string, data json.RawMessage) (any, error) {
			res, err := s.Handle(method, data)
			switch {
			case errors.Is(err, viewer.ErrUnknownMethod):
				return nil, fmt.Errorf("%w : %s", webui.ErrUnknownMethod, method)
			case err == nil && (method == "viewer.enregistrer" || method == "viewer.recharger"):
				st.notified = false
				if method == "viewer.enregistrer" {
					a.deps.Log.Info("fichier enregistre", "fichier", s.Doc.Path)
				}
			}
			return res, err
		},
		Resource:      s.Image,
		UnsavedPrompt: "Les modifications de « " + name + " » n'ont pas été enregistrées.\n\nFermer la fenêtre et les abandonner ?",
		OnClosed: func() {
			delete(a.viewers.open, key)
			if len(a.viewers.open) == 0 {
				a.stopViewerWatch()
			}
		},
	})
	if err != nil {
		a.showWebError(err)
		return
	}
	a.viewers.open[key] = st
	a.startViewerWatch()
}

func (a *App) startViewerWatch() {
	if a.viewers.stop != nil {
		return
	}
	stop := make(chan struct{})
	a.viewers.stop = stop
	go func() {
		t := time.NewTicker(viewerWatchPeriod)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.mw.Synchronize(a.checkViewerFiles)
			}
		}
	}()
}

func (a *App) stopViewerWatch() {
	if a.viewers.stop != nil {
		close(a.viewers.stop)
		a.viewers.stop = nil
	}
}

// checkViewerFiles signale a chaque page, une seule fois par changement, un
// fichier modifie ou supprime sur le disque.
func (a *App) checkViewerFiles() {
	for key, st := range a.viewers.open {
		if st.notified || !st.s.Doc.Changed() {
			continue
		}
		w := a.web.Find(key)
		if w == nil {
			continue
		}
		state := "modifie"
		if _, err := os.Stat(st.s.Doc.Path); errors.Is(err, os.ErrNotExist) {
			state = "supprime"
		}
		if w.Emit("viewer.fichier", map[string]string{"etat": state}) == nil {
			st.notified = true
		}
	}
}
