//go:build windows

package ui

import (
	"fmt"
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/config"
	"procwatch/internal/engine"
)

// ruleRow associe une regle a son etat de surveillance courant.
type ruleRow struct {
	watcher   config.Watcher
	status    engine.Status
	hasStatus bool
}

// rulesModel alimente le tableau de la fenetre principale.
//
// Il implemente walk.ItemChecker : la premiere colonne porte une case a cocher
// qui active ou desactive la regle. Le modele ne connait pas le magasin de
// configuration, il delegue l'ecriture a setEnabled, renseigne par App.
type rulesModel struct {
	walk.TableModelBase
	rows       []ruleRow
	setEnabled func(id string, enabled bool) error
}

func (m *rulesModel) RowCount() int { return len(m.rows) }

func (m *rulesModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	r := m.rows[row]
	switch col {
	case 0:
		// Colonne de la case a cocher : le texte resterait colle a celle-ci.
		return ""
	case 1:
		return ruleStateLabel(r)
	case 2:
		return r.watcher.Name
	case 3:
		return r.watcher.ProcessBaseName()
	case 4:
		return orDash(r.watcher.WindowTitle)
	case 5:
		return orDash(r.watcher.CmdFilter)
	case 6:
		return initCell(r.watcher)
	case 7:
		return scriptCell(r.watcher.StartScript)
	case 8:
		return scriptCell(r.watcher.StopScript)
	}
	return ""
}

// Checked implemente walk.ItemChecker.
func (m *rulesModel) Checked(index int) bool {
	r, ok := m.at(index)
	return ok && r.watcher.Enabled
}

// SetChecked implemente walk.ItemChecker : appelee par walk sur un clic dans la
// case a cocher ou sur la barre d'espace.
func (m *rulesModel) SetChecked(index int, checked bool) error {
	r, ok := m.at(index)
	if !ok || m.setEnabled == nil {
		return nil
	}
	if err := m.setEnabled(r.watcher.ID, checked); err != nil {
		return err
	}
	// Le rafraichissement complet du tableau passe par Synchronize, donc apres
	// le retour de ce gestionnaire : la ligne est mise a jour tout de suite
	// pour que la case et la colonne "Etat" ne clignotent pas.
	m.rows[index].watcher.Enabled = checked
	return nil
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

// initCell affiche le script d'initialisation suivi de sa condition de
// declenchement : sans cela, elle ne serait visible que dans le formulaire.
func initCell(w config.Watcher) string {
	name := scriptCell(w.InitScript)
	if name == "-" {
		return name
	}
	switch w.InitCondition.Normalized() {
	case config.InitAlways:
		return name + " (toujours)"
	case config.InitIfRunning:
		return name + " (si en cours)"
	default:
		return name + " (si absent)"
	}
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

// ---------------------------------------------------------------------------
// Contenu de la fenetre principale
// ---------------------------------------------------------------------------

// rulesViewChildren decrit le contenu de la fenetre principale. Les
// gestionnaires referencent les champs de App, renseignes a la creation.
func (a *App) rulesViewChildren() []Widget {
	return []Widget{
		TableView{
			AssignTo: &a.rulesTV,
			Model:    a.rulesModel,
			// La case a cocher de la premiere colonne remplace l'ancien bouton
			// "Activer / Desactiver".
			CheckBoxes: true,
			Columns: []TableViewColumn{
				{Title: "Active", Width: 60},
				{Title: "Etat", Width: 100},
				{Title: "Nom", Width: 170},
				{Title: "Processus", Width: 130},
				{Title: "Titre de fenetre", Width: 140},
				{Title: "Filtre arguments", Width: 130},
				{Title: "Init", Width: 200},
				{Title: "Start", Width: 100},
				{Title: "Stop", Width: 100},
			},
			OnItemActivated: func() { a.onEditRule() },
			StretchFactor:   3,
		},

		Label{AssignTo: &a.statusLB, Text: ""},

		Composite{
			Layout: HBox{MarginsZero: true},
			Children: []Widget{
				PushButton{Text: "Ajouter...", MinSize: Size{Width: 100}, OnClicked: func() { a.onAddRule() }},
				PushButton{Text: "Modifier...", MinSize: Size{Width: 100}, OnClicked: func() { a.onEditRule() }},
				PushButton{Text: "Dupliquer", MinSize: Size{Width: 100}, OnClicked: func() { a.onDuplicateRule() }},
				PushButton{Text: "Supprimer", MinSize: Size{Width: 100}, OnClicked: func() { a.onDeleteRule() }},
				HSpacer{},
				PushButton{Text: "Options...", MinSize: Size{Width: 100}, OnClicked: func() { a.showOptionsDialog() }},
				PushButton{Text: "Fermer", MinSize: Size{Width: 100}, OnClicked: func() { a.hideMainWindow() }},
			},
		},

		Label{
			Text: "Fermer masque simplement cette fenetre : la surveillance continue en arriere-plan. " +
				"Pour arreter ProcWatch, utilisez \"Quitter\" dans le menu de l'icone de notification.",
		},
	}
}

// refreshRules reconstruit le tableau a partir de la configuration et de
// l'etat publie par le moteur, en conservant la ligne selectionnee.
func (a *App) refreshRules() {
	if a.rulesTV == nil {
		return
	}

	selected := ""
	if r, ok := a.rulesModel.at(a.rulesTV.CurrentIndex()); ok {
		selected = r.watcher.ID
	}

	cfg := a.deps.Store.Config()
	var snapshot engine.Snapshot
	if a.deps.Engine != nil {
		snapshot = a.deps.Engine.Snapshot()
	}
	statuses := make(map[string]engine.Status, len(snapshot.Statuses))
	for _, s := range snapshot.Statuses {
		statuses[s.ID] = s
	}

	rows := make([]ruleRow, 0, len(cfg.Watchers))
	for _, w := range cfg.Watchers {
		row := ruleRow{watcher: w}
		if s, ok := statuses[w.ID]; ok {
			row.status = s
			row.hasStatus = true
		}
		rows = append(rows, row)
	}
	a.rulesModel.rows = rows
	a.rulesModel.PublishRowsReset()

	if selected != "" {
		for i, r := range a.rulesModel.rows {
			if r.watcher.ID == selected {
				_ = a.rulesTV.SetCurrentIndex(i)
				break
			}
		}
	}

	if a.statusLB != nil {
		state := "suspendue"
		if snapshot.Enabled {
			state = "active"
		}
		_ = a.statusLB.SetText(fmt.Sprintf(
			"Surveillance %s - %s - %d regle(s) - configuration : %s",
			state, detectionSummary(cfg), len(cfg.Watchers), a.deps.Store.Path()))
	}
}

// ---------------------------------------------------------------------------
// Actions du tableau
// ---------------------------------------------------------------------------

func (a *App) currentRule() (config.Watcher, bool) {
	if a.rulesTV == nil {
		return config.Watcher{}, false
	}
	r, ok := a.rulesModel.at(a.rulesTV.CurrentIndex())
	if !ok {
		showWarning(a.mw, "Selection", "Selectionnez d'abord une regle dans la liste.")
		return config.Watcher{}, false
	}
	return r.watcher, true
}

func (a *App) saveRule(w config.Watcher) {
	if err := a.deps.Store.Update(func(c *config.Config) error {
		c.Upsert(w)
		return nil
	}); err != nil {
		showError(a.mw, "Enregistrement impossible", err)
		return
	}
	a.refreshRules()
}

func (a *App) onAddRule() {
	cfg := a.deps.Store.Config()
	draft := config.Watcher{ID: cfg.NewID(), Enabled: true}

	saved, ok := runWatcherDialog(a.mw, a.dialogDeps(), draft, true)
	if !ok {
		return
	}

	err := a.deps.Store.Update(func(c *config.Config) error {
		// L'identifiant est recalcule au moment de l'ecriture : la
		// configuration a pu changer pendant la saisie.
		if c.IndexByID(saved.ID) >= 0 {
			saved.ID = c.NewID()
		}
		c.Upsert(saved)
		return nil
	})
	if err != nil {
		showError(a.mw, "Enregistrement impossible", err)
		return
	}

	a.deps.Log.Info("regle ajoutee", "regle", saved.Name, "processus", saved.ProcessName)
	a.refreshRules()
}

func (a *App) onEditRule() {
	w, ok := a.currentRule()
	if !ok {
		return
	}
	if saved, ok := runWatcherDialog(a.mw, a.dialogDeps(), w, false); ok {
		a.saveRule(saved)
	}
}

func (a *App) onDuplicateRule() {
	w, ok := a.currentRule()
	if !ok {
		return
	}
	copyOf := w
	copyOf.Name = w.Name + " (copie)"

	if err := a.deps.Store.Update(func(c *config.Config) error {
		copyOf.ID = c.NewID()
		c.Upsert(copyOf)
		return nil
	}); err != nil {
		showError(a.mw, "Duplication impossible", err)
		return
	}
	a.refreshRules()
}

// setRuleEnabled est appelee depuis la case a cocher du tableau. Elle passe par
// le magasin, comme toute modification : le moteur est prevenu par la
// rediffusion, jamais directement.
func (a *App) setRuleEnabled(id string, enabled bool) error {
	err := a.deps.Store.Update(func(c *config.Config) error {
		w, ok := c.FindByID(id)
		if !ok {
			return fmt.Errorf("la regle %q n'existe plus", id)
		}
		w.Enabled = enabled
		c.Upsert(w)
		return nil
	})
	if err != nil {
		showError(a.mw, "Enregistrement impossible", err)
		return err
	}
	a.deps.Log.Info("regle basculee", "regle", id, "active", enabled)
	return nil
}

func (a *App) onDeleteRule() {
	w, ok := a.currentRule()
	if !ok {
		return
	}
	if !confirm(a.mw, "Supprimer la regle",
		fmt.Sprintf("Supprimer definitivement la regle \"%s\" ?", w.Name)) {
		return
	}
	if err := a.deps.Store.Update(func(c *config.Config) error {
		c.Remove(w.ID)
		return nil
	}); err != nil {
		showError(a.mw, "Suppression impossible", err)
		return
	}
	a.refreshRules()
}
