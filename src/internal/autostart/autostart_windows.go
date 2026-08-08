//go:build windows

// Package autostart gere le lancement de l'application a l'ouverture de
// session Windows, via la cle de registre Run de l'utilisateur courant.
//
// Le choix de HKEY_CURRENT_USER (et non HKEY_LOCAL_MACHINE) est deliberé :
// aucune elevation de privileges n'est requise, et le reglage suit le profil
// de l'utilisateur.
package autostart

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const runKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`

// Enabled indique si l'entree existe et retourne la commande enregistree.
func Enabled(name string) (bool, string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.QUERY_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, "", nil
		}
		return false, "", fmt.Errorf("ouverture de la cle Run : %w", err)
	}
	defer key.Close()

	value, _, err := key.GetStringValue(name)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return false, "", nil
		}
		return false, "", fmt.Errorf("lecture de la valeur %s : %w", name, err)
	}
	return strings.TrimSpace(value) != "", value, nil
}

// Enable inscrit la commande de demarrage automatique.
func Enable(name, command string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("ouverture en ecriture de la cle Run : %w", err)
	}
	defer key.Close()

	if err := key.SetStringValue(name, command); err != nil {
		return fmt.Errorf("ecriture de la valeur %s : %w", name, err)
	}
	return nil
}

// Disable supprime l'entree. L'absence d'entree n'est pas une erreur.
func Disable(name string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("ouverture en ecriture de la cle Run : %w", err)
	}
	defer key.Close()

	if err := key.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("suppression de la valeur %s : %w", name, err)
	}
	return nil
}
