//go:build windows

package ui

import (
	"sort"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/proc"
)

// processChoice est le resultat du selecteur de processus.
type processChoice struct {
	Name    string
	Cmdline string
}

// processRow agrege les instances d'un meme executable.
type processRow struct {
	Name     string
	Count    int
	PID      int32
	Cmdline  string
	resolved bool
}

// processModel alimente le tableau du selecteur.
//
// walk.TableModelBase fournit la notification de changement, walk.SorterBase
// la gestion du tri par en-tete ; seule la comparaison est a ecrire.
type processModel struct {
	walk.TableModelBase
	walk.SorterBase

	all  []*processRow
	rows []*processRow

	filter    string
	onlyExe   bool
	sortCol   int
	sortOrder walk.SortOrder
}

func newProcessModel() *processModel {
	return &processModel{onlyExe: true, sortCol: 0, sortOrder: walk.SortAscending}
}

func (m *processModel) RowCount() int { return len(m.rows) }

func (m *processModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	r := m.rows[row]
	switch col {
	case 0:
		return r.Name
	case 1:
		return r.Count
	case 2:
		return int(r.PID)
	}
	return ""
}

func (m *processModel) Sort(col int, order walk.SortOrder) error {
	m.sortCol, m.sortOrder = col, order
	m.sortRows()
	return m.SorterBase.Sort(col, order)
}

func (m *processModel) sortRows() {
	sort.SliceStable(m.rows, func(i, j int) bool {
		a, b := m.rows[i], m.rows[j]
		var less bool
		switch m.sortCol {
		case 1:
			less = a.Count < b.Count
		case 2:
			less = a.PID < b.PID
		default:
			less = strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		if m.sortOrder == walk.SortDescending {
			return !less
		}
		return less
	})
}

func (m *processModel) row(index int) *processRow {
	if index < 0 || index >= len(m.rows) {
		return nil
	}
	return m.rows[index]
}

// reload interroge le systeme et regroupe les instances par nom.
func (m *processModel) reload(prober proc.Prober) error {
	if prober == nil {
		return proc.ErrUnsupportedPlatform
	}
	list, err := prober.List()
	if err != nil {
		return err
	}

	grouped := make(map[string]*processRow, len(list))
	for _, p := range list {
		key := proc.NormalizeName(p.Name)
		if key == "" {
			continue
		}
		if row, ok := grouped[key]; ok {
			row.Count++
			if p.PID < row.PID {
				row.PID = p.PID
			}
			continue
		}
		grouped[key] = &processRow{Name: p.Name, Count: 1, PID: p.PID}
	}

	m.all = make([]*processRow, 0, len(grouped))
	for _, row := range grouped {
		m.all = append(m.all, row)
	}
	m.apply()
	return nil
}

// apply reconstruit la vue filtree puis notifie le tableau.
func (m *processModel) apply() {
	needle := strings.ToLower(strings.TrimSpace(m.filter))

	m.rows = make([]*processRow, 0, len(m.all))
	for _, row := range m.all {
		if m.onlyExe && !strings.HasSuffix(strings.ToLower(row.Name), ".exe") {
			continue
		}
		if needle != "" && !strings.Contains(strings.ToLower(row.Name), needle) {
			continue
		}
		m.rows = append(m.rows, row)
	}

	m.sortRows()
	m.PublishRowsReset()
}

func (m *processModel) setFilter(text string) {
	m.filter = text
	m.apply()
}

func (m *processModel) setOnlyExe(only bool) {
	m.onlyExe = only
	m.apply()
}

// runProcessPicker affiche la liste des processus en cours d'execution.
func runProcessPicker(owner walk.Form, d dialogDeps) (processChoice, bool) {
	var (
		dlg       *walk.Dialog
		tv        *walk.TableView
		searchLE  *walk.LineEdit
		cmdLE     *walk.LineEdit
		exeCB     *walk.CheckBox
		countLB   *walk.Label
		acceptPB  *walk.PushButton
		cancelPB  *walk.PushButton
	)

	model := newProcessModel()
	choice := processChoice{}
	accepted := false

	updateCount := func() {
		if countLB != nil {
			_ = countLB.SetText(strconv.Itoa(len(model.rows)) +
				" processus affiche(s) sur " + strconv.Itoa(len(model.all)))
		}
	}

	// La ligne de commande n'est lue que pour la ligne selectionnee : cette
	// operation ouvre le processus vise et couterait cher sur une liste
	// complete.
	showCmdline := func() {
		// L'evenement peut survenir pendant la construction de la fenetre,
		// avant l'affectation des widgets.
		if tv == nil || cmdLE == nil {
			return
		}
		row := model.row(tv.CurrentIndex())
		if row == nil {
			_ = cmdLE.SetText("")
			return
		}
		if !row.resolved {
			line, err := d.prober.Cmdline(row.PID)
			if err != nil {
				line = "(ligne de commande inaccessible : droits insuffisants)"
			}
			row.Cmdline = line
			row.resolved = true
		}
		_ = cmdLE.SetText(row.Cmdline)
	}

	accept := func() {
		if tv == nil {
			return
		}
		row := model.row(tv.CurrentIndex())
		if row == nil {
			showWarning(dlg, "Selection", "Selectionnez un processus dans la liste.")
			return
		}
		showCmdline()
		choice = processChoice{Name: row.Name, Cmdline: row.Cmdline}
		accepted = true
		dlg.Accept()
	}

	reload := func() {
		if err := model.reload(d.prober); err != nil {
			showError(dlg, "Liste des processus", err)
			return
		}
		updateCount()
	}

	if _, err := (Dialog{
		AssignTo:      &dlg,
		Title:         "Selectionner un processus",
		Icon:          iconProp(d.icon),
		DefaultButton: &acceptPB,
		CancelButton:  &cancelPB,
		MinSize:       Size{Width: 640, Height: 480},
		Layout:        VBox{},
		Children: []Widget{

			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					Label{Text: "Rechercher :"},
					LineEdit{
						AssignTo: &searchLE,
						OnTextChanged: func() {
							// Les evenements peuvent survenir pendant la
							// construction, avant l'affectation des widgets.
							if searchLE == nil {
								return
							}
							model.setFilter(searchLE.Text())
							updateCount()
						},
					},
					CheckBox{
						AssignTo: &exeCB,
						Text:     "Uniquement les .exe",
						Checked:  true,
						OnCheckedChanged: func() {
							if exeCB == nil {
								return
							}
							model.setOnlyExe(exeCB.Checked())
							updateCount()
						},
					},
					PushButton{Text: "Actualiser", OnClicked: func() { reload() }},
				},
			},

			TableView{
				AssignTo: &tv,
				Model:    model,
				Columns: []TableViewColumn{
					{Title: "Processus", Width: 260},
					{Title: "Instances", Width: 90},
					{Title: "PID", Width: 90},
				},
				OnCurrentIndexChanged: showCmdline,
				OnItemActivated:       accept,
				StretchFactor:         3,
			},

			Label{AssignTo: &countLB, Text: ""},

			Label{Text: "Ligne de commande :"},
			LineEdit{AssignTo: &cmdLE, ReadOnly: true},

			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					HSpacer{},
					PushButton{AssignTo: &acceptPB, Text: "Selectionner", MinSize: Size{Width: 110}, OnClicked: accept},
					PushButton{AssignTo: &cancelPB, Text: "Annuler", MinSize: Size{Width: 110}, OnClicked: func() { dlg.Cancel() }},
				},
			},
		},
	}).Create(owner); err != nil {
		showError(owner, "Selecteur de processus", err)
		return choice, false
	}

	reload()
	dlg.Run()

	return choice, accepted
}
