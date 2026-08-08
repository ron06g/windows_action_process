//go:build windows

package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/config"
	"procwatch/internal/engine"
)

// refreshInterval cadence la mise a jour de la colonne "Etat".
const refreshInterval = 2 * time.Second

type ruleRow struct {
	watcher   config.Watcher
	status    engine.Status
	hasStatus bool
}

// rulesModel alimente le tableau du gestionnaire de regles.
type rulesModel struct {
	walk.TableModelBase
	rows []ruleRow
}

func (m *rulesModel) RowCount() int { return len(m.rows) }

func (m *rulesModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	r := m.rows[row]
	switch col {
	case 0:
		return ruleStateLabel(r)
	case 1:
		return r.watcher.Name
	case 2:
		return r.watcher.ProcessBaseName()
	case 3:
		return orDash(r.watcher.CmdFilter)
	case 4:
		return scriptCell(r.watcher.InitScript)
	case 5:
		return scriptCell(r.watcher.StartScript)
	case 6:
		return scriptCell(r.watcher.StopScript)
	}
	return ""
}

func (m *rulesModel) at(index int) (ruleRow, bool) {
	if index < 0 || index >= len(m.rows) {
		return ruleRow{}, false
	}
	return m.rows[index], true
}

func ruleStateLabel(r ruleRow) string {
	if !r.watcher.Enabled {
		return "Desactivee"
	}
	if !r.hasStatus {
		return "..."
	}
	label := r.status.StateLabel()
	if r.status.Running && r.status.Matches > 1 {
		label = fmt.Sprintf("%s (%d)", label, r.status.Matches)
	}
	return label
}

func scriptCell(path string) string {
	path = strings.Trim(strings.TrimSpace(path), `"`)
	if path == "" {
		return "-"
	}
	if i := strings.LastIndexAny(path, `\/`); i >= 0 {
		return path[i+1:]
	}
	return path
}

// runRulesDialog affiche le gestionnaire de regles : liste, etat temps reel et
// operations d'edition.
func runRulesDialog(owner walk.Form, d dialogDeps) error {
	var (
		dlg      *walk.Dialog
		tv       *walk.TableView
		statusLB *walk.Label
		closePB  *walk.PushButton
	)

	model := &rulesModel{}
	closed := false

	// selectedID conserve la selection au travers des rafraichissements.
	selectedID := func() string {
		if tv == nil {
			return ""
		}
		if r, ok := model.at(tv.CurrentIndex()); ok {
			return r.watcher.ID
		}
		return ""
	}

	refresh := func() {
		if tv == nil {
			return
		}
		previous := selectedID()

		cfg := d.store.Config()
		var snapshot engine.Snapshot
		if d.engine != nil {
			snapshot = d.engine.Snapshot()
		}
		statuses := make(map[string]engine.Status, len(snapshot.Statuses))
		for _, s := range snapshot.Statuses {
			statuses[s.ID] = s
		}

		model.rows = make([]ruleRow, 0, len(cfg.Watchers))
		for _, w := range cfg.Watchers {
			row := ruleRow{watcher: w}
			if s, ok := statuses[w.ID]; ok {
				row.status = s
				row.hasStatus = true
			}
			model.rows = append(model.rows, row)
		}
		model.PublishRowsReset()

		if previous != "" {
			for i, r := range model.rows {
				if r.watcher.ID == previous {
					_ = tv.SetCurrentIndex(i)
					break
				}
			}
		}

		if statusLB != nil {
			state := "suspendue"
			if snapshot.Enabled {
				state = "active"
			}
			_ = statusLB.SetText(fmt.Sprintf(
				"Surveillance %s - intervalle %d s - %d regle(s) - configuration : %s",
				state, cfg.PollIntervalSeconds, len(cfg.Watchers), d.store.Path()))
		}
	}

	current := func() (config.Watcher, bool) {
		if tv == nil {
			return config.Watcher{}, false
		}
		r, ok := model.at(tv.CurrentIndex())
		if !ok {
			showWarning(dlg, "Selection", "Selectionnez d'abord une regle dans la liste.")
			return config.Watcher{}, false
		}
		return r.watcher, true
	}

	saveWatcher := func(w config.Watcher) {
		if err := d.store.Update(func(c *config.Config) error {
			c.Upsert(w)
			return nil
		}); err != nil {
			showError(dlg, "Enregistrement impossible", err)
			return
		}
		refresh()
	}

	onAdd := func() {
		cfg := d.store.Config()
		draft := config.Watcher{ID: cfg.NewID(), Enabled: true}
		if saved, ok := runWatcherDialog(dlg, d, draft, true); ok {
			if err := d.store.Update(func(c *config.Config) error {
				if c.IndexByID(saved.ID) >= 0 {
					saved.ID = c.NewID()
				}
				c.Upsert(saved)
				return nil
			}); err != nil {
				showError(dlg, "Enregistrement impossible", err)
				return
			}
			refresh()
		}
	}

	onEdit := func() {
		w, ok := current()
		if !ok {
			return
		}
		if saved, ok := runWatcherDialog(dlg, d, w, false); ok {
			saveWatcher(saved)
		}
	}

	onDuplicate := func() {
		w, ok := current()
		if !ok {
			return
		}
		copyOf := w
		copyOf.Name = w.Name + " (copie)"
		if err := d.store.Update(func(c *config.Config) error {
			copyOf.ID = c.NewID()
			c.Upsert(copyOf)
			return nil
		}); err != nil {
			showError(dlg, "Duplication impossible", err)
			return
		}
		refresh()
	}

	onToggle := func() {
		w, ok := current()
		if !ok {
			return
		}
		w.Enabled = !w.Enabled
		saveWatcher(w)
	}

	onDelete := func() {
		w, ok := current()
		if !ok {
			return
		}
		if !confirm(dlg, "Supprimer la regle",
			fmt.Sprintf("Supprimer definitivement la regle \"%s\" ?", w.Name)) {
			return
		}
		if err := d.store.Update(func(c *config.Config) error {
			c.Remove(w.ID)
			return nil
		}); err != nil {
			showError(dlg, "Suppression impossible", err)
			return
		}
		refresh()
	}

	if _, err := (Dialog{
		AssignTo:     &dlg,
		Title:        "Gestionnaire de regles",
		Icon:         iconProp(d.icon),
		CancelButton: &closePB,
		MinSize:      Size{Width: 900, Height: 460},
		Layout:       VBox{},
		Children: []Widget{

			TableView{
				AssignTo: &tv,
				Model:    model,
				Columns: []TableViewColumn{
					{Title: "Etat", Width: 100},
					{Title: "Nom", Width: 180},
					{Title: "Processus", Width: 130},
					{Title: "Filtre", Width: 110},
					{Title: "Init", Width: 110},
					{Title: "Start", Width: 110},
					{Title: "Stop", Width: 110},
				},
				OnItemActivated: func() { onEdit() },
				StretchFactor:   3,
			},

			Label{AssignTo: &statusLB, Text: ""},

			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					PushButton{Text: "Ajouter...", MinSize: Size{Width: 100}, OnClicked: onAdd},
					PushButton{Text: "Modifier...", MinSize: Size{Width: 100}, OnClicked: onEdit},
					PushButton{Text: "Dupliquer", MinSize: Size{Width: 100}, OnClicked: onDuplicate},
					PushButton{Text: "Activer / Desactiver", MinSize: Size{Width: 140}, OnClicked: onToggle},
					PushButton{Text: "Supprimer", MinSize: Size{Width: 100}, OnClicked: onDelete},
					HSpacer{},
					PushButton{AssignTo: &closePB, Text: "Fermer", MinSize: Size{Width: 100}, OnClicked: func() { dlg.Accept() }},
				},
			},
		},
	}).Create(owner); err != nil {
		return fmt.Errorf("creation de la fenetre : %w", err)
	}

	refresh()

	// Rafraichissement periodique de la colonne "Etat" : le moteur continue de
	// tourner pendant que la fenetre est ouverte.
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(refreshInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				dlg.Synchronize(func() {
					if !closed {
						refresh()
					}
				})
			}
		}
	}()

	dlg.Run()
	closed = true
	close(stop)

	return nil
}
