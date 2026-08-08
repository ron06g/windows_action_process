//go:build windows

package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/config"
	"procwatch/internal/executor"
	"procwatch/internal/proc"
)

// testTimeout borne l'execution declenchee par le bouton "Tester".
const testTimeout = 60 * time.Second

// runWatcherDialog affiche le formulaire de creation ou de modification d'une
// regle. Le second retour indique si l'utilisateur a valide.
//
// La fenetre ne touche pas au magasin de configuration : elle produit une
// valeur, l'appelant decide de l'enregistrer. Cette separation permet de
// reutiliser le formulaire depuis le gestionnaire de regles.
func runWatcherDialog(owner walk.Form, d dialogDeps, in config.Watcher, isNew bool) (config.Watcher, bool) {
	var (
		dlg       *walk.Dialog
		nameLE    *walk.LineEdit
		procLE    *walk.LineEdit
		titleLE   *walk.LineEdit
		filterLE  *walk.LineEdit
		initLE    *walk.LineEdit
		absentRB  *walk.RadioButton
		runningRB *walk.RadioButton
		alwaysRB  *walk.RadioButton
		startLE   *walk.LineEdit
		stopLE    *walk.LineEdit
		delayNE   *walk.NumberEdit
		enabledCB *walk.CheckBox
		hintLB    *walk.Label
		acceptPB  *walk.PushButton
		cancelPB  *walk.PushButton
	)

	result := in
	accepted := false

	title := "Modifier le suivi"
	if isNew {
		title = "Ajouter un suivi"
	}

	// Les widgets n'existent pas encore : les gestionnaires passent par un
	// accesseur, evalue au moment du clic.
	browse := func(get func() *walk.LineEdit, caption string) func() {
		return func() {
			le := get()
			if path, ok := browseScript(dlg, caption, le.Text()); ok {
				_ = le.SetText(path)
			}
		}
	}
	test := func(get func() *walk.LineEdit, label string) func() {
		return func() {
			testScript(owner, d, in, get().Text(), label)
		}
	}

	searchProcess := func() {
		choice, ok := runProcessSearch(dlg, d, processChoice{
			Process:     procLE.Text(),
			WindowTitle: titleLE.Text(),
			CmdFilter:   filterLE.Text(),
		})
		if !ok {
			return
		}
		_ = procLE.SetText(choice.Process)
		_ = titleLE.SetText(choice.WindowTitle)
		_ = filterLE.SetText(choice.CmdFilter)
	}

	// initCondition lit le groupe de boutons radio. Checked() interroge le
	// controle lui-meme : l'exclusion mutuelle est assuree par Windows.
	initCondition := func() config.InitCondition {
		switch {
		case alwaysRB != nil && alwaysRB.Checked():
			return config.InitAlways
		case runningRB != nil && runningRB.Checked():
			return config.InitIfRunning
		default:
			return config.InitIfAbsent
		}
	}

	save := func() {
		w := in
		w.Name = strings.TrimSpace(nameLE.Text())
		w.ProcessName = strings.TrimSpace(procLE.Text())
		w.WindowTitle = strings.TrimSpace(titleLE.Text())
		w.CmdFilter = strings.TrimSpace(filterLE.Text())
		w.InitScript = strings.TrimSpace(initLE.Text())
		w.InitCondition = initCondition()
		w.StartScript = strings.TrimSpace(startLE.Text())
		w.StopScript = strings.TrimSpace(stopLE.Text())
		w.InitDelaySeconds = int(delayNE.Value())
		w.Enabled = enabledCB.Checked()

		if err := w.Validate(); err != nil {
			showWarning(dlg, "Saisie incomplete", err.Error())
			return
		}
		if _, err := proc.NewMatcher(proc.Criteria{
			ProcessName: w.ProcessName,
			CmdFilter:   w.CmdFilter,
			WindowTitle: w.WindowTitle,
		}); err != nil {
			showWarning(dlg, "Critere invalide",
				"Les criteres de detection ne sont pas exploitables :\n\n"+err.Error())
			return
		}

		result = w
		accepted = true
		dlg.Accept()
	}

	form := Dialog{
		AssignTo:      &dlg,
		Title:         title,
		Icon:          iconProp(d.icon),
		DefaultButton: &acceptPB,
		CancelButton:  &cancelPB,
		MinSize:       Size{Width: 700, Height: 470},
		Layout:        VBox{},
		Children: []Widget{

			GroupBox{
				Title:  "Cible",
				Layout: Grid{Columns: 3},
				Children: []Widget{
					Label{Text: "Nom de la regle :"},
					LineEdit{AssignTo: &nameLE, Text: in.Name, ColumnSpan: 2},

					Label{Text: "Processus :"},
					LineEdit{AssignTo: &procLE, Text: in.ProcessName},
					PushButton{Text: "Rechercher un processus...", OnClicked: searchProcess},

					Label{Text: "Titre de fenetre :"},
					LineEdit{AssignTo: &titleLE, Text: in.WindowTitle, ColumnSpan: 2},

					Label{Text: "Filtre arguments :"},
					LineEdit{AssignTo: &filterLE, Text: in.CmdFilter, ColumnSpan: 2},

					Label{Text: ""},
					Label{
						AssignTo: &hintLB,
						Text: "Titre et arguments sont optionnels et cumulatifs. Sous-chaine insensible a la casse, " +
							"ou \"re:\" suivi d'une expression reguliere.",
						ColumnSpan: 2,
					},
				},
			},

			GroupBox{
				Title:  "Scripts declenches",
				Layout: Grid{Columns: 4},
				Children: []Widget{

					Label{Text: "Initialisation :"},
					LineEdit{AssignTo: &initLE, Text: in.InitScript},
					PushButton{Text: "Parcourir...", OnClicked: browse(func() *walk.LineEdit { return initLE }, "Script d'initialisation")},
					PushButton{Text: "Tester", OnClicked: test(func() *walk.LineEdit { return initLE }, "init")},

					// Les trois boutons radio doivent etre des enfants
					// consecutifs d'un meme conteneur : c'est ce qui les
					// constitue en groupe exclusif.
					Label{Text: "Declencher :"},
					Composite{
						Layout:     HBox{MarginsZero: true},
						ColumnSpan: 3,
						Children: []Widget{
							RadioButton{AssignTo: &absentRB, Text: "si le processus est absent"},
							RadioButton{AssignTo: &runningRB, Text: "si le processus est en cours"},
							RadioButton{AssignTo: &alwaysRB, Text: "a chaque demarrage"},
							HSpacer{},
						},
					},

					Label{Text: "Demarrage :"},
					LineEdit{AssignTo: &startLE, Text: in.StartScript},
					PushButton{Text: "Parcourir...", OnClicked: browse(func() *walk.LineEdit { return startLE }, "Script de demarrage")},
					PushButton{Text: "Tester", OnClicked: test(func() *walk.LineEdit { return startLE }, "start")},

					Label{Text: "Arret :"},
					LineEdit{AssignTo: &stopLE, Text: in.StopScript},
					PushButton{Text: "Parcourir...", OnClicked: browse(func() *walk.LineEdit { return stopLE }, "Script d'arret")},
					PushButton{Text: "Tester", OnClicked: test(func() *walk.LineEdit { return stopLE }, "stop")},

					Label{Text: "Delai d'init (s) :"},
					NumberEdit{
						AssignTo: &delayNE,
						Value:    float64(in.InitDelaySeconds),
						MinValue: 0,
						MaxValue: float64(config.MaxInitDelaySeconds),
						Decimals: 0,
					},
					Label{Text: "0 = delai global", ColumnSpan: 2},

					// La ligne complete : un libelle place dans les colonnes des
					// boutons serait tronque par la grille.
					Label{Text: ""},
					Label{
						Text:       "Le script d'initialisation ne part qu'au demarrage de ProcWatch, ce delai ecoule.",
						ColumnSpan: 3,
					},
				},
			},

			CheckBox{AssignTo: &enabledCB, Text: "Regle active", Checked: in.Enabled},

			Composite{
				Layout: HBox{MarginsZero: true},
				Children: []Widget{
					HSpacer{},
					PushButton{AssignTo: &acceptPB, Text: "Enregistrer", MinSize: Size{Width: 110}, OnClicked: save},
					PushButton{AssignTo: &cancelPB, Text: "Annuler", MinSize: Size{Width: 110}, OnClicked: func() { dlg.Cancel() }},
				},
			},
		},
	}

	// Create puis Run, plutot que Run seul : un bouton radio n'a pas de
	// propriete declarative d'etat initial, il faut le cocher une fois les
	// widgets construits. Create ne retourne qu'une erreur, la ou Run en
	// retourne deux.
	if err := form.Create(owner); err != nil {
		showError(owner, "Formulaire de suivi", err)
		return in, false
	}

	switch in.InitCondition.Normalized() {
	case config.InitAlways:
		alwaysRB.SetChecked(true)
	case config.InitIfRunning:
		runningRB.SetChecked(true)
	default:
		absentRB.SetChecked(true)
	}

	dlg.Run()

	return result, accepted
}

// testScript execute immediatement un script pour verifier son chemin.
//
// L'execution a lieu dans une goroutine : une commande lente ne doit pas figer
// la fenetre. Le compte rendu est affiche via la fenetre principale, qui
// survit a la fermeture du formulaire.
func testScript(owner walk.Form, d dialogDeps, w config.Watcher, command, label string) {
	command = strings.TrimSpace(command)
	if command == "" {
		showWarning(owner, "Test", "Aucun script n'est renseigne pour cette action.")
		return
	}
	if d.runner == nil {
		return
	}

	cfg := d.store.Config()
	spec := executor.Spec{
		Key:        w.ID,
		Label:      w.Name + " / " + label + " (test)",
		Command:    command,
		Timeout:    testTimeout,
		HideWindow: cfg.HideScriptWindows,
	}

	go func() {
		res := d.runner.RunSync(context.Background(), spec)
		owner.Synchronize(func() {
			report := fmt.Sprintf("Commande : %s\nMode : %s\nDuree : %s\nCode de sortie : %d",
				command, res.Plan.Kind.String(), res.Duration.Round(time.Millisecond), res.ExitCode)
			if res.Detached {
				report += "\n\nLe script a laisse un programme actif en arriere-plan ; " +
					"il continue de tourner apres la fin du test."
			}
			if res.Output != "" {
				report += "\n\nSortie :\n" + truncate(res.Output, 1200)
			}
			if res.Succeeded() {
				showInfo(owner, "Test reussi", report)
				return
			}
			if res.Err != nil {
				report += "\n\nErreur : " + res.Err.Error()
			}
			showWarning(owner, "Test en echec", report)
		})
	}()
}
