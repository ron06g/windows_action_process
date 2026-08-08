//go:build windows

package ui

import (
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"

	"procwatch/internal/appinfo"
	"procwatch/internal/autostart"
	"procwatch/internal/config"
	"procwatch/internal/platform"
)

// Bornes du curseur d'intervalle de scrutation : de 0,5 s a 5 s par pas de
// 0,5 s. Une valeur plus longue reste possible dans config.json ; la page
// d'options couvre la plage d'usage courant.
const (
	sliderStepSeconds = 0.5
	sliderMinPos      = 1  // 0,5 s
	sliderMaxPos      = 10 // 5 s
)

// autostartTarget est l'etat de demarrage automatique choisi dans la page.
type autostartTarget int

const (
	autostartNone autostartTarget = iota
	autostartUser
	autostartMachine
)

// showOptionsDialog affiche la page d'options : demarrage automatique et mode
// de detection. Les reglages de detection passent par le magasin, comme toute
// modification de configuration ; le demarrage automatique s'ecrit dans le
// registre, hors configuration.
func (a *App) showOptionsDialog() {
	var (
		dlg        *walk.Dialog
		noneRB     *walk.RadioButton
		userRB     *walk.RadioButton
		machineRB  *walk.RadioButton
		pollRB     *walk.RadioButton
		eventsRB   *walk.RadioButton
		intervalSL *walk.Slider
		intervalLB *walk.Label
		acceptPB   *walk.PushButton
		cancelPB   *walk.PushButton
	)

	cfg := a.deps.Store.Config()

	userOn, _, err := autostart.EnabledAt(autostart.ScopeUser, appinfo.Name)
	if err != nil {
		a.deps.Log.Warn("lecture du demarrage automatique (session)", "erreur", err)
	}
	machineOn, _, err := autostart.EnabledAt(autostart.ScopeMachine, appinfo.Name)
	if err != nil {
		a.deps.Log.Warn("lecture du demarrage automatique (machine)", "erreur", err)
	}

	updateIntervalLabel := func() {
		if intervalSL == nil || intervalLB == nil {
			return
		}
		_ = intervalLB.SetText(formatSeconds(float64(intervalSL.Value()) * sliderStepSeconds))
	}
	updateControls := func() {
		if intervalSL == nil || pollRB == nil {
			return
		}
		intervalSL.SetEnabled(pollRB.Checked())
	}

	save := func() {
		mode := config.DetectPolling
		if eventsRB != nil && eventsRB.Checked() {
			mode = config.DetectEvents
		}
		seconds := float64(intervalSL.Value()) * sliderStepSeconds

		if err := a.deps.Store.Update(func(c *config.Config) error {
			c.DetectionMode = mode
			c.PollIntervalSeconds = seconds
			return nil
		}); err != nil {
			showError(dlg, "Enregistrement impossible", err)
			return
		}

		target := autostartNone
		switch {
		case machineRB != nil && machineRB.Checked():
			target = autostartMachine
		case userRB != nil && userRB.Checked():
			target = autostartUser
		}
		a.applyAutostart(target)

		a.deps.Log.Info("options enregistrees",
			"mode", mode.Label(),
			"intervalle_s", seconds,
			"demarrage_auto", int(target))
		dlg.Accept()
	}

	form := Dialog{
		AssignTo:      &dlg,
		Title:         "Options de " + appinfo.Name,
		Icon:          iconProp(a.icon),
		DefaultButton: &acceptPB,
		CancelButton:  &cancelPB,
		MinSize:       Size{Width: 600, Height: 440},
		Layout:        VBox{},
		Children: []Widget{

			GroupBox{
				Title:  "Demarrage automatique",
				Layout: VBox{},
				Children: []Widget{
					// Les trois boutons doivent rester des enfants consecutifs
					// du meme conteneur pour former un groupe exclusif.
					RadioButton{AssignTo: &noneRB, Text: "Ne pas lancer " + appinfo.Name + " automatiquement"},
					RadioButton{AssignTo: &userRB, Text: "Au demarrage de ma session (utilisateur courant)"},
					RadioButton{AssignTo: &machineRB, Text: "Pour tous les utilisateurs, a l'ouverture de session (droits administrateur)"},
					Label{
						Text: "L'option \"tous les utilisateurs\" s'ecrit dans le registre de la machine : " +
							"sa modification peut declencher une invite de securite Windows.",
					},
				},
			},

			GroupBox{
				Title:  "Detection des processus",
				Layout: VBox{},
				Children: []Widget{
					RadioButton{
						AssignTo:  &pollRB,
						Text:      "Scrutation periodique : la liste des processus est relue a intervalle fixe",
						OnClicked: updateControls,
					},
					RadioButton{
						AssignTo:  &eventsRB,
						Text:      "Evenements Windows : le systeme signale chaque changement (recommande)",
						OnClicked: updateControls,
					},
					Composite{
						Layout: HBox{},
						Children: []Widget{
							Label{Text: "Intervalle de scrutation :"},
							Slider{
								AssignTo:       &intervalSL,
								MinValue:       sliderMinPos,
								MaxValue:       sliderMaxPos,
								OnValueChanged: updateIntervalLabel,
							},
							Label{AssignTo: &intervalLB, Text: "", MinSize: Size{Width: 50}},
						},
					},
					Label{
						Text: "En mode evenements, le processeur n'est sollicite qu'aux changements de l'etat " +
							"du systeme ; un balayage complet de controle reste effectue toutes les 30 secondes. " +
							"L'inventaire du demarrage, les scripts d'initialisation et les criteres de detection " +
							"(nom, titre de fenetre, arguments) sont identiques dans les deux modes.",
					},
				},
			},

			VSpacer{},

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

	// Create puis Run : les boutons radio et le curseur n'ont pas d'etat
	// initial declaratif fiable, ils sont regles une fois construits.
	if err := form.Create(a.mw); err != nil {
		showError(a.mw, "Page d'options", err)
		return
	}

	switch {
	case machineOn:
		machineRB.SetChecked(true)
	case userOn:
		userRB.SetChecked(true)
	default:
		noneRB.SetChecked(true)
	}

	if cfg.DetectionMode.Normalized() == config.DetectEvents {
		eventsRB.SetChecked(true)
	} else {
		pollRB.SetChecked(true)
	}

	pos := int(math.Round(cfg.PollIntervalSeconds / sliderStepSeconds))
	if pos < sliderMinPos {
		pos = sliderMinPos
	}
	if pos > sliderMaxPos {
		pos = sliderMaxPos
	}
	intervalSL.SetValue(pos)
	updateIntervalLabel()
	updateControls()

	dlg.Run()
}

// applyAutostart aligne les inscriptions de demarrage automatique sur la cible
// choisie : au plus une des deux portees est inscrite, sans quoi l'application
// serait lancee deux fois a l'ouverture de session.
func (a *App) applyAutostart(target autostartTarget) {
	name := appinfo.Name
	command := autostart.CommandLine(a.deps.ExePath, a.deps.Store.Path(), a.deps.ConfigIsDefault)

	// Portee session : ecriture directe, jamais d'elevation.
	var err error
	if target == autostartUser {
		err = autostart.EnableAt(autostart.ScopeUser, name, command)
	} else {
		err = autostart.DisableAt(autostart.ScopeUser, name)
	}
	if err != nil {
		showError(a.mw, "Demarrage automatique", err)
	}

	// Portee machine : l'ecriture pouvant exiger une elevation, elle n'a lieu
	// que si l'etat inscrit differe reellement de la cible.
	machineOn, machineCmd, err := autostart.EnabledAt(autostart.ScopeMachine, name)
	if err != nil {
		showError(a.mw, "Demarrage automatique", err)
		return
	}
	wantMachine := target == autostartMachine
	if machineOn == wantMachine && (!wantMachine || machineCmd == command) {
		return
	}

	// Tentative directe : reussit si ProcWatch tourne deja en administrateur.
	if wantMachine {
		err = autostart.EnableAt(autostart.ScopeMachine, name, command)
	} else {
		err = autostart.DisableAt(autostart.ScopeMachine, name)
	}
	if err == nil {
		return
	}
	if !errors.Is(err, os.ErrPermission) {
		showError(a.mw, "Demarrage automatique", err)
		return
	}

	// Refus d'acces attendu : relance de l'executable en mode assistant via
	// l'invite UAC. L'attente se fait hors du fil de l'interface.
	action := "disable"
	if wantMachine {
		action = "enable"
	}
	args := []string{"-autostart-machine=" + action}
	if !a.deps.ConfigIsDefault {
		args = append(args, "-config", a.deps.Store.Path())
	}

	a.deps.Log.Info("elevation demandee pour le demarrage automatique machine", "action", action)
	go func() {
		code, elevErr := platform.RunElevated(a.deps.ExePath, args)
		a.mw.Synchronize(func() {
			switch {
			case errors.Is(elevErr, platform.ErrElevationCancelled):
				showWarning(a.mw, "Demarrage automatique",
					"Le reglage \"tous les utilisateurs\" n'a pas ete modifie : l'elevation a ete refusee.")
			case elevErr != nil:
				showError(a.mw, "Demarrage automatique", elevErr)
			case code != 0:
				showWarning(a.mw, "Demarrage automatique",
					fmt.Sprintf("L'assistant d'inscription a signale une erreur (code %d). Consultez le journal.", code))
			default:
				a.deps.Log.Info("demarrage automatique machine mis a jour", "action", action)
			}
		})
	}()
}

// formatSeconds affiche une duree en secondes avec la virgule decimale
// francaise : "2 s", "0,5 s".
func formatSeconds(s float64) string {
	return strings.Replace(strconv.FormatFloat(s, 'f', -1, 64), ".", ",", 1) + " s"
}

// detectionSummary resume le mode de detection pour les libelles d'etat.
func detectionSummary(cfg config.Config) string {
	if cfg.DetectionMode.Normalized() == config.DetectEvents {
		return "evenements Windows"
	}
	return "scrutation toutes les " + formatSeconds(cfg.PollIntervalSeconds)
}
