//go:build windows

// Package autostart gere le lancement de l'application a l'ouverture de
// session Windows, via les cles de registre Run.
//
// Deux portees :
//   - ScopeUser (HKEY_CURRENT_USER) : aucune elevation requise, le reglage
//     suit le profil de l'utilisateur ;
//   - ScopeMachine (HKEY_LOCAL_MACHINE) : l'application est lancee a
//     l'ouverture de session de chaque compte de la machine. L'ecriture exige
//     des droits d'administrateur ; la lecture, non.
//
// Un service Windows a ete ecarte deliberement : un service vit dans la
// session 0, sans acces au bureau, ce qui interdit l'icone de notification et
// l'execution des scripts dans la session de l'utilisateur. La cle Run de la
// machine realise le besoin (demarrage pour tous les utilisateurs) sans
// sacrifier le fonctionnement.
package autostart

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// Scope designe l'emplacement de l'inscription.
type Scope int

const (
	// ScopeUser inscrit le demarrage pour la session de l'utilisateur courant.
	ScopeUser Scope = iota
	// ScopeMachine inscrit le demarrage pour tous les utilisateurs.
	ScopeMachine
)

func (s Scope) root() registry.Key {
	if s == ScopeMachine {
		return registry.LOCAL_MACHINE
	}
	return registry.CURRENT_USER
}

// Label retourne le libelle affiche dans l'interface et le journal.
func (s Scope) Label() string {
	if s == ScopeMachine {
		return "tous les utilisateurs"
	}
	return "session courante"
}

// EnabledAt indique si l'entree existe a la portee donnee et retourne la
// commande enregistree.
func EnabledAt(scope Scope, name string) (bool, string, error) {
	key, err := registry.OpenKey(scope.root(), runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, "", nil
		}
		return false, "", fmt.Errorf("ouverture de la cle Run (%s) : %w", scope.Label(), err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, "", nil
		}
		return false, "", fmt.Errorf("lecture de la valeur %s (%s) : %w", name, scope.Label(), err)
	}
	return strings.TrimSpace(value) != "", value, nil
}

// EnableAt inscrit la commande de demarrage automatique a la portee donnee.
// Pour ScopeMachine, l'appel echoue avec un refus d'acces si le processus
// n'est pas eleve ; l'appelant decide alors de la marche a suivre (relance en
// mode assistant via l'invite UAC).
func EnableAt(scope Scope, name, command string) error {
	key, _, err := registry.CreateKey(scope.root(), runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("ouverture en ecriture de la cle Run (%s) : %w", scope.Label(), err)
	}
	defer key.Close()

	if err := key.SetStringValue(name, command); err != nil {
		return fmt.Errorf("ecriture de la valeur %s (%s) : %w", name, scope.Label(), err)
	}
	return nil
}

// DisableAt supprime l'entree a la portee donnee. L'absence d'entree n'est pas
// une erreur.
func DisableAt(scope Scope, name string) error {
	key, err := registry.OpenKey(scope.root(), runKeyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("ouverture en ecriture de la cle Run (%s) : %w", scope.Label(), err)
	}
	defer key.Close()

	if err := key.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("suppression de la valeur %s (%s) : %w", name, scope.Label(), err)
	}
	return nil
}
