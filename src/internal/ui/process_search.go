//go:build windows

package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/proc"
)

// maxAutoExpand borne le depliage automatique de l'arborescence : deplier des
// centaines de noeuds serait lent et illisible.
const maxAutoExpand = 250

// processChoice transporte les trois criteres entre la fenetre de recherche et
// le formulaire de suivi.
type processChoice struct {
	Process     string
	WindowTitle string
	CmdFilter   string
}

// ---------------------------------------------------------------------------
// Modele d'arborescence
// ---------------------------------------------------------------------------

// procNode est un processus dans l'arborescence.
//
// children contient toute la descendance reelle ; shown uniquement celle
// retenue par le filtre courant. L'interface walk.TreeItem est servie par
// shown, ce qui permet de filtrer sans reconstruire les noeuds.
type procNode struct {
	pid     int32
	ppid    int32
	name    string
	titles  []string
	cmdline string
	// resolved evite de rouvrir le processus a chaque frappe au clavier.
	resolved bool

	parent   *procNode
	children []*procNode

	matched    bool
	shown      []*procNode
	treeParent *procNode
}

func (n *procNode) Text() string {
	label := n.name + "  (" + strconv.Itoa(int(n.pid)) + ")"
	if len(n.titles) > 0 {
		label += "  -  " + truncate(n.titles[0], 60)
	}
	return label
}

func (n *procNode) Parent() walk.TreeItem {
	// Un pointeur nul type ne doit jamais etre retourne comme interface : walk
	// le comparerait a non-nil.
	if n.treeParent == nil {
		return nil
	}
	return n.treeParent
}

func (n *procNode) ChildCount() int { return len(n.shown) }

func (n *procNode) ChildAt(index int) walk.TreeItem {
	if index < 0 || index >= len(n.shown) {
		return nil
	}
	return n.shown[index]
}

// procTreeModel expose l'arborescence filtree au TreeView.
type procTreeModel struct {
	walk.TreeModelBase

	all   []*procNode
	byPID map[int32]*procNode
	roots []*procNode
}

func (m *procTreeModel) RootCount() int { return len(m.roots) }

func (m *procTreeModel) RootAt(index int) walk.TreeItem {
	if index < 0 || index >= len(m.roots) {
		return nil
	}
	return m.roots[index]
}

// load construit l'arborescence complete a partir de l'inventaire systeme.
func (m *procTreeModel) load(prober proc.Prober) error {
	if prober == nil {
		return proc.ErrUnsupportedPlatform
	}

	processes, err := prober.List()
	if err != nil {
		return err
	}
	windows, err := prober.Windows()
	if err != nil {
		// Les titres ne sont qu'un complement : leur absence ne doit pas
		// empecher l'affichage de l'arborescence.
		windows = nil
	}
	titles := proc.TitlesByPID(windows)

	m.all = make([]*procNode, 0, len(processes))
	m.byPID = make(map[int32]*procNode, len(processes))

	for _, p := range processes {
		node := &procNode{pid: p.PID, ppid: p.ParentPID, name: p.Name, titles: titles[p.PID]}
		m.all = append(m.all, node)
		m.byPID[p.PID] = node
	}

	// Rattachement parent -> enfants. Un parent deja termine (PID recycle ou
	// absent) fait du processus une racine.
	for _, node := range m.all {
		if parent, ok := m.byPID[node.ppid]; ok && parent != node {
			node.parent = parent
			parent.children = append(parent.children, node)
		}
	}

	sortNodes(m.all)
	for _, node := range m.all {
		sortNodes(node.children)
	}
	return nil
}

func sortNodes(nodes []*procNode) {
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		an, bn := strings.ToLower(a.name), strings.ToLower(b.name)
		if an != bn {
			return an < bn
		}
		return a.pid < b.pid
	})
}

// applyFilter recalcule l'arborescence visible.
//
// Un noeud est conserve s'il correspond, si l'un de ses ancetres correspond
// (pour voir la descendance d'un processus retenu) ou si l'un de ses
// descendants correspond (pour conserver le chemin qui y mene).
func (m *procTreeModel) applyFilter(name, title, args proc.TextFilter, resolve func(*procNode)) int {
	matches := 0
	for _, node := range m.all {
		ok := name.Matches(node.name) && title.MatchesAny(node.titles)
		if ok && args.Active() {
			// Resolution paresseuse : seuls les candidats deja retenus sur le
			// nom et le titre paient le cout d'ouverture du processus.
			resolve(node)
			ok = args.Matches(node.cmdline)
		}
		node.matched = ok
		node.shown = nil
		node.treeParent = nil
		if ok {
			matches++
		}
	}

	keep := make(map[*procNode]bool, len(m.all))
	for _, node := range m.all {
		if !node.matched {
			continue
		}
		keep[node] = true
		for p := node.parent; p != nil && !keep[p]; p = p.parent {
			keep[p] = true
		}
		markDescendants(node, keep)
	}

	m.roots = m.roots[:0]
	for _, node := range m.all {
		if !keep[node] {
			continue
		}
		if node.parent != nil && keep[node.parent] {
			node.treeParent = node.parent
			node.parent.shown = append(node.parent.shown, node)
			continue
		}
		m.roots = append(m.roots, node)
	}

	m.PublishItemsReset(nil)
	return matches
}

func markDescendants(node *procNode, keep map[*procNode]bool) {
	for _, child := range node.children {
		if keep[child] {
			continue
		}
		keep[child] = true
		markDescendants(child, keep)
	}
}

func (m *procTreeModel) shownCount() int {
	total := 0
	var walkNodes func(nodes []*procNode)
	walkNodes = func(nodes []*procNode) {
		for _, n := range nodes {
			total++
			walkNodes(n.shown)
		}
	}
	walkNodes(m.roots)
	return total
}

// ---------------------------------------------------------------------------
// Fenetre de recherche
// ---------------------------------------------------------------------------

// runProcessSearch affiche l'arborescence des processus actifs et permet de
// mettre au point les trois criteres de detection avant de les reporter dans
// le formulaire de suivi.
func runProcessSearch(owner walk.Form, d dialogDeps, in processChoice) (processChoice, bool) {
	var (
		dlg       *walk.Dialog
		tv        *walk.TreeView
		procLE    *walk.LineEdit
		titleLE   *walk.LineEdit
		argsLE    *walk.LineEdit
		countLB   *walk.Label
		detailsTE *walk.TextEdit
		applyPB   *walk.PushButton
		cancelPB  *walk.PushButton
	)

	model := &procTreeModel{}
	result := in
	accepted := false

	resolveCmdline := func(node *procNode) {
		if node.resolved || d.prober == nil {
			return
		}
		node.resolved = true
		if line, err := d.prober.Cmdline(node.pid); err == nil {
			node.cmdline = line
		}
	}

	expandAll := func() {
		if tv == nil || model.shownCount() > maxAutoExpand {
			return
		}
		var expand func(nodes []*procNode)
		expand = func(nodes []*procNode) {
			for _, n := range nodes {
				if len(n.shown) > 0 {
					_ = tv.SetExpanded(n, true)
					expand(n.shown)
				}
			}
		}
		expand(model.roots)
	}

	refilter := func() {
		if procLE == nil || titleLE == nil || argsLE == nil {
			return
		}

		nameF, errName := proc.NewTextFilter(procLE.Text())
		titleF, errTitle := proc.NewTextFilter(titleLE.Text())
		argsF, errArgs := proc.NewTextFilter(argsLE.Text())

		if countLB != nil {
			switch {
			case errName != nil:
				_ = countLB.SetText("Critere \"Processus\" invalide : " + errName.Error())
				return
			case errTitle != nil:
				_ = countLB.SetText("Critere \"Titre de fenetre\" invalide : " + errTitle.Error())
				return
			case errArgs != nil:
				_ = countLB.SetText("Critere \"Filtre arguments\" invalide : " + errArgs.Error())
				return
			}
		}

		matches := model.applyFilter(nameF, titleF, argsF, resolveCmdline)
		expandAll()

		if countLB != nil {
			_ = countLB.SetText(fmt.Sprintf("%d processus correspondent aux criteres (sur %d actifs).",
				matches, len(model.all)))
		}
	}

	selectedNode := func() *procNode {
		if tv == nil {
			return nil
		}
		node, _ := tv.CurrentItem().(*procNode)
		return node
	}

	showDetails := func() {
		if detailsTE == nil {
			return
		}
		node := selectedNode()
		if node == nil {
			_ = detailsTE.SetText("Selectionnez un processus dans l'arborescence.")
			return
		}
		resolveCmdline(node)

		var b strings.Builder
		fmt.Fprintf(&b, "Processus       : %s\r\n", node.name)
		fmt.Fprintf(&b, "PID             : %d\r\n", node.pid)
		if node.parent != nil {
			fmt.Fprintf(&b, "Parent          : %s (%d)\r\n", node.parent.name, node.parent.pid)
		} else {
			fmt.Fprintf(&b, "Parent          : %d (hors inventaire)\r\n", node.ppid)
		}
		fmt.Fprintf(&b, "Enfants directs : %d\r\n\r\n", len(node.children))

		// Les titres de fenetres sont courts et constituent le critere le plus
		// souvent recherche : ils passent avant la ligne de commande, qui peut
		// occuper des dizaines de lignes une fois repliee.
		b.WriteString("Fenetres :\r\n")
		if len(node.titles) == 0 {
			b.WriteString("  (aucune fenetre visible)\r\n")
		}
		for _, t := range node.titles {
			b.WriteString("  - " + t + "\r\n")
		}

		b.WriteString("\r\nLigne de commande :\r\n")
		if node.cmdline != "" {
			// Pas d'indentation : la ligne de commande se replie sur la largeur
			// du panneau, autant lui laisser toute la place.
			b.WriteString(node.cmdline + "\r\n")
		} else {
			b.WriteString("  (inaccessible : processus systeme ou droits insuffisants)\r\n")
		}

		_ = detailsTE.SetText(b.String())
	}

	// useNode reporte le processus selectionne dans les criteres. Le travail
	// est differe : modifier l'arborescence pendant le traitement d'un
	// evenement du TreeView reviendrait a la reconstruire sous ses pieds.
	useNode := func() {
		node := selectedNode()
		if node == nil {
			return
		}
		name := node.name
		title := ""
		if len(node.titles) > 0 {
			title = node.titles[0]
		}
		dlg.Synchronize(func() {
			_ = procLE.SetText(name)
			if title != "" {
				_ = titleLE.SetText(title)
			}
		})
	}

	reload := func() {
		if err := model.load(d.prober); err != nil {
			showError(dlg, "Inventaire des processus", err)
			return
		}
		refilter()
		showDetails()
	}

	apply := func() {
		choice := processChoice{
			Process:     strings.TrimSpace(procLE.Text()),
			WindowTitle: strings.TrimSpace(titleLE.Text()),
			CmdFilter:   strings.TrimSpace(argsLE.Text()),
		}
		if choice.Process == "" {
			showWarning(dlg, "Critere manquant",
				"Renseignez un nom de processus, ou selectionnez-en un dans l'arborescence "+
					"puis utilisez \"Reporter la selection\".")
			return
		}
		if _, err := proc.NewMatcher(proc.Criteria{
			ProcessName: choice.Process,
			CmdFilter:   choice.CmdFilter,
			WindowTitle: choice.WindowTitle,
		}); err != nil {
			showWarning(dlg, "Criteres invalides", err.Error())
			return
		}

		result = choice
		accepted = true
		dlg.Accept()
	}

	if err := (Dialog{
		AssignTo:      &dlg,
		Title:         "Recherche de processus",
		Icon:          iconProp(d.icon),
		DefaultButton: &applyPB,
		CancelButton:  &cancelPB,
		MinSize:       Size{Width: 1000, Height: 640},
		Layout:        VBox{},
		Children: []Widget{

			GroupBox{
				Title:  "Criteres de detection (filtrent l'arborescence en temps reel)",
				Layout: Grid{Columns: 3},
				Children: []Widget{
					Label{Text: "Processus :"},
					LineEdit{AssignTo: &procLE, Text: in.Process, OnTextChanged: func() { refilter() }},
					Label{Text: "nom de l'executable"},

					Label{Text: "Titre de fenetre :"},
					LineEdit{AssignTo: &titleLE, Text: in.WindowTitle, OnTextChanged: func() { refilter() }},
					Label{Text: "sous-chaine, ou \"re:\" suivi d'une expression reguliere"},

					Label{Text: "Filtre arguments :"},
					LineEdit{AssignTo: &argsLE, Text: in.CmdFilter, OnTextChanged: func() { refilter() }},
					Label{Text: "recherche dans la ligne de commande"},

					Label{Text: ""},
					Label{AssignTo: &countLB, Text: "", ColumnSpan: 2},
				},
			},

			HSplitter{
				StretchFactor: 3,
				Children: []Widget{
					TreeView{
						AssignTo: &tv,
						Model:    model,
						// Le partage est volontairement proche de la moitie :
						// une ligne de commande de plusieurs milliers de
						// caracteres a besoin de largeur pour rester lisible une
						// fois repliee, et les libelles de l'arborescence
						// tiennent dans ce qui reste.
						MinSize:              Size{Width: 380},
						StretchFactor:        1,
						OnCurrentItemChanged: func() { showDetails() },
						OnItemActivated:      func() { useNode() },
					},
					TextEdit{
						AssignTo: &detailsTE,
						ReadOnly: true,
						VScroll:  true,
						// HScroll est volontairement absent : il ajouterait le
						// style WS_HSCROLL, qui desactive le repli automatique
						// du contenu. Les lignes de commande, parfois longues de
						// plusieurs milliers de caracteres, se replient donc sur
						// la largeur du volet.
						MinSize:       Size{Width: 440},
						StretchFactor: 1,
					},
				},
			},

			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					PushButton{Text: "Actualiser", MinSize: Size{Width: 100}, OnClicked: func() { reload() }},
					PushButton{Text: "Reporter la selection", MinSize: Size{Width: 150}, OnClicked: func() { useNode() }},
					HSpacer{},
					PushButton{AssignTo: &applyPB, Text: "Appliquer", MinSize: Size{Width: 110}, OnClicked: apply},
					PushButton{AssignTo: &cancelPB, Text: "Annuler", MinSize: Size{Width: 110}, OnClicked: func() { dlg.Cancel() }},
				},
			},
		},
	}).Create(owner); err != nil {
		showError(owner, "Recherche de processus", err)
		return in, false
	}

	reload()
	dlg.Run()

	return result, accepted
}
