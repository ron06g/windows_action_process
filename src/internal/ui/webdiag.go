//go:build windows

package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"time"

	"procwatch/internal/appinfo"
	"procwatch/internal/webui"
)

// Fenetre de diagnostic des fenetres web : verifie le pont de messages et
// l'isolement reseau, et sert de banc de mesure (-webselftest). Accessible
// depuis le menu de l'icone avec l'option -webdebug.

const webDiagnosticKey = "diagnostic"

func (a *App) showWebDiagnostic() {
	if _, err := a.openWebDiagnostic(false, nil, nil); err != nil {
		a.showWebError(err)
	}
}

// showWebError presente l'echec d'ouverture d'une fenetre web, avec le lien
// de telechargement quand c'est le runtime qui manque.
func (a *App) showWebError(err error) {
	if errors.Is(err, webui.ErrRuntimeMissing) {
		showError(a.mw, appinfo.Name, fmt.Errorf("%w\n\nIl s'installe depuis le site de Microsoft :\n%s\n\n"+
			"La surveillance des processus n'en depend pas et continue de fonctionner.",
			webui.ErrRuntimeMissing, webui.RuntimeDownloadURL))
		return
	}
	showError(a.mw, appinfo.Name, err)
}

func (a *App) openWebDiagnostic(background bool, onReady func(*webui.Window), onClosed func()) (*webui.Window, error) {
	return a.web.Open(webui.WindowSpec{
		Key:        webDiagnosticKey,
		Title:      "Diagnostic WebView2 — " + appinfo.Name,
		Width:      760,
		Height:     720,
		MinWidth:   560,
		MinHeight:  420,
		NoActivate: background,
		Page:       "diagnostic.html",
		Handler:    a.webDiagnosticHandler,
		OnReady: func(w *webui.Window) {
			_ = w.Emit("diag.ouverture", map[string]int64{"ms": w.ReadyAfter().Milliseconds()})
			if onReady != nil {
				onReady(w)
			}
		},
		OnClosed: onClosed,
	})
}

func (a *App) webDiagnosticHandler(w *webui.Window, method string, data json.RawMessage) (any, error) {
	switch method {
	case "diag.info":
		runtime, _ := a.web.RuntimeVersion()
		return map[string]string{
			"version": appinfo.FullVersion(),
			"runtime": runtime,
			"dossier": a.web.DataDir(),
		}, nil
	case "diag.ping":
		return data, nil
	case "diag.fermer":
		w.Close()
		return nil, nil
	}
	return nil, fmt.Errorf("%w : %s", webui.ErrUnknownMethod, method)
}

// runWebSelfTest ouvre et ferme la fenetre de diagnostic `cycles` fois,
// journalise chaque etape, puis quitte l'application. Les pauses laissent a
// un outil de mesure externe le temps d'echantillonner la memoire dans
// chaque etat (repos, fenetre ouverte, fenetre fermee).
func (a *App) runWebSelfTest(cycles int) {
	const (
		settle  = 10 * time.Second
		hold    = 3 * time.Second
		timeout = 30 * time.Second
	)
	log := a.deps.Log.With("diagnostic", "webselftest")

	time.Sleep(settle)
	log.Info("etape", "etat", "repos initial")

	for i := 1; i <= cycles; i++ {
		ready := make(chan time.Duration, 1)
		closed := make(chan struct{}, 1)

		a.mw.Synchronize(func() {
			_, err := a.openWebDiagnostic(true,
				func(w *webui.Window) { ready <- w.ReadyAfter() },
				func() { closed <- struct{}{} })
			if err != nil {
				log.Error("ouverture impossible", "erreur", err)
				ready <- -1
			}
		})

		select {
		case d := <-ready:
			if d < 0 {
				a.mw.Synchronize(a.quit)
				return
			}
			log.Info("etape", "etat", "ouverte", "cycle", i, "ouverture_ms", d.Milliseconds())
		case <-time.After(timeout):
			log.Error("fenetre jamais prete", "cycle", i)
			a.mw.Synchronize(a.quit)
			return
		}

		time.Sleep(hold)
		a.mw.Synchronize(func() { a.web.Close(webDiagnosticKey) })

		select {
		case <-closed:
		case <-time.After(timeout):
			log.Error("fenetre jamais fermee", "cycle", i)
		}
		time.Sleep(hold)
		log.Info("etape", append([]any{"etat", "fermee", "cycle", i}, goMemory()...)...)
	}

	time.Sleep(settle)
	log.Info("etape", append([]any{"etat", "repos final"}, goMemory()...)...)
	a.mw.Synchronize(a.quit)
}

// goMemory resume l'occupation memoire cote Go : elle permet de distinguer,
// dans une derive de la memoire du processus, la part de Go de celle du code
// natif charge par WebView2.
func goMemory() []any {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	mb := func(b uint64) string { return fmt.Sprintf("%.1f", float64(b)/(1<<20)) }
	return []any{
		"go_tas_mo", mb(ms.HeapInuse),
		"go_retenu_mo", mb(ms.HeapSys - ms.HeapReleased),
		"go_total_mo", mb(ms.Sys - ms.HeapReleased),
		"goroutines", runtime.NumGoroutine(),
	}
}
