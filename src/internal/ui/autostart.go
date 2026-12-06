//go:build windows

package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"procwatch/internal/appinfo"
	"procwatch/internal/autostart"
	"procwatch/internal/options"
	"procwatch/internal/platform"
)

// Demarrage automatique : lecture et inscription dans les cles Run du
// registre (session et poste). La description presentee a la page vient du
// paquet options. La cle du poste peut exiger une elevation : l'executable
// est alors relance en mode assistant via l'invite UAC.

func (a *App) autostartCommand() string {
	return autostart.CommandLine(a.deps.ExePath, a.deps.Store.Path(), a.deps.ConfigIsDefault)
}

// autostartState lit les deux inscriptions et en deduit le mode affiche.
func (a *App) autostartState() (options.Autostart, options.AutostartStatus) {
	name := appinfo.Name
	userOn, userCmd, uErr := autostart.EnabledAt(autostart.ScopeUser, name)
	machineOn, machineCmd, mErr := autostart.EnabledAt(autostart.ScopeMachine, name)

	mode, st := options.DescribeAutostart(options.Registered{
		UserOn: userOn, MachineOn: machineOn, UserCommand: userCmd, MachineCommand: machineCmd,
	}, a.autostartCommand(), name)

	if err := errors.Join(uErr, mErr); err != nil {
		a.deps.Log.Warn("lecture du demarrage automatique", "erreur", err)
		st = options.AutostartFailure(fmt.Errorf("lecture du registre impossible : %w", err))
	}
	return mode, st
}

// setAutostart aligne les inscriptions sur le mode demande : au plus une des
// deux cles, sans quoi ProcWatch serait lance deux fois a l'ouverture de
// session.
//
// Si l'ecriture de la cle du poste exige une elevation, la fonction rend
// aussitot le mode vise et un etat d'attente ; done recoit le resultat
// definitif, sur le fil de l'interface, une fois l'invite traitee.
func (a *App) setAutostart(target options.Autostart, done func(options.Autostart, options.AutostartStatus)) (options.Autostart, options.AutostartStatus) {
	name := appinfo.Name
	command := a.autostartCommand()

	failed := func(err error) (options.Autostart, options.AutostartStatus) {
		a.deps.Log.Error("demarrage automatique", "cible", string(target), "erreur", err)
		mode, _ := a.autostartState()
		return mode, options.AutostartFailure(err)
	}
	setUser := func(on bool) error {
		if on {
			return autostart.EnableAt(autostart.ScopeUser, name, command)
		}
		return autostart.DisableAt(autostart.ScopeUser, name)
	}

	// La cle de session s'ecrit sans elevation. En visant le poste, elle n'est
	// retiree qu'une fois la cle du poste ecrite : un refus de l'invite ne
	// doit pas laisser ProcWatch sans aucun demarrage automatique.
	wantMachine := target == options.AutostartMachine
	if !wantMachine {
		if err := setUser(target == options.AutostartUser); err != nil {
			return failed(err)
		}
	}
	afterMachine := func() error {
		if wantMachine {
			return setUser(false)
		}
		return nil
	}

	machineOn, machineCmd, err := autostart.EnabledAt(autostart.ScopeMachine, name)
	if err != nil {
		return failed(err)
	}
	if machineOn == wantMachine && (!wantMachine || strings.EqualFold(machineCmd, command)) {
		if err := afterMachine(); err != nil {
			return failed(err)
		}
		return a.autostartState()
	}

	// Tentative directe : reussit si ProcWatch tourne deja en administrateur.
	if wantMachine {
		err = autostart.EnableAt(autostart.ScopeMachine, name, command)
	} else {
		err = autostart.DisableAt(autostart.ScopeMachine, name)
	}
	if err == nil {
		if err := afterMachine(); err != nil {
			return failed(err)
		}
		return a.autostartState()
	}
	if !errors.Is(err, os.ErrPermission) {
		return failed(err)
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
			var failure *options.AutostartStatus
			switch {
			case errors.Is(elevErr, platform.ErrElevationCancelled):
				st := options.AutostartRefused()
				failure = &st
			case elevErr != nil:
				st := options.AutostartFailure(elevErr)
				failure = &st
			case code != 0:
				st := options.AutostartFailure(fmt.Errorf("l'assistant d'inscription a signalé une erreur (code %d) : voir le journal", code))
				failure = &st
			default:
				a.deps.Log.Info("demarrage automatique machine mis a jour", "action", action)
				if err := afterMachine(); err != nil {
					st := options.AutostartFailure(err)
					failure = &st
				}
			}
			mode, st := a.autostartState()
			if failure != nil {
				st = *failure
			}
			done(mode, st)
		})
	}()

	return target, options.AutostartPending(name)
}
