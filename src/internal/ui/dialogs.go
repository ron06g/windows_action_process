//go:build windows

package ui

import (
	"path/filepath"
	"strings"

	"github.com/lxn/walk"

	"procwatch/internal/appinfo"
)

// scriptFilter est le filtre du selecteur de fichiers pour les scripts.
const scriptFilter = "Scripts et programmes (*.bat;*.cmd;*.ps1;*.exe)|*.bat;*.cmd;*.ps1;*.exe|" +
	"Fichiers de commandes (*.bat;*.cmd)|*.bat;*.cmd|" +
	"Scripts PowerShell (*.ps1)|*.ps1|" +
	"Executables (*.exe)|*.exe|" +
	"Tous les fichiers (*.*)|*.*"

func showInfo(owner walk.Form, title, message string) {
	walk.MsgBox(owner, title, message, walk.MsgBoxOK|walk.MsgBoxIconInformation)
}

func showWarning(owner walk.Form, title, message string) {
	walk.MsgBox(owner, title, message, walk.MsgBoxOK|walk.MsgBoxIconWarning)
}

func showError(owner walk.Form, title string, err error) {
	message := title
	if err != nil {
		message = err.Error()
	}
	walk.MsgBox(owner, appinfo.Name+" - "+title, message, walk.MsgBoxOK|walk.MsgBoxIconError)
}

func confirm(owner walk.Form, title, message string) bool {
	return walk.MsgBox(owner, title, message,
		walk.MsgBoxYesNo|walk.MsgBoxIconQuestion|walk.MsgBoxDefButton2) == walk.DlgCmdYes
}

// browseScript ouvre la boite de dialogue Windows d'ouverture de fichier.
func browseScript(owner walk.Form, title, current string) (string, bool) {
	dlg := new(walk.FileDialog)
	dlg.Title = title
	dlg.Filter = scriptFilter

	if current = strings.Trim(strings.TrimSpace(current), `"`); current != "" {
		if dir := filepath.Dir(current); dir != "" && dir != "." {
			dlg.InitialDirPath = dir
		}
	}

	accepted, err := dlg.ShowOpen(owner)
	if err != nil || !accepted {
		return "", false
	}
	return dlg.FilePath, true
}

// iconProp evite de transmettre un pointeur nul type a la couche declarative,
// qui testerait la valeur comme non nulle.
func iconProp(icon *walk.Icon) interface{} {
	if icon == nil {
		return nil
	}
	return icon
}

// truncate raccourcit un texte pour l'affichage.
func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 3 || len([]rune(s)) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max-3]) + "..."
}

// orDash retourne un tiret pour les valeurs vides, plus lisible dans un tableau.
func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
