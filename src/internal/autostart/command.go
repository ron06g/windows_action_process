package autostart

import "strings"

// CommandLine construit la ligne inscrite dans le registre.
//
// Le chemin de configuration n'est transmis que s'il a ete impose au
// lancement : en mode portable (config.json a cote de l'executable), la ligne
// se reduit au chemin de l'executable, ce qui permet de deplacer le dossier
// sans casser le demarrage automatique... a condition de reactiver l'option.
func CommandLine(exePath, configPath string, configIsDefault bool) string {
	line := quote(exePath)
	if !configIsDefault && strings.TrimSpace(configPath) != "" {
		line += " -config " + quote(configPath)
	}
	return line
}

func quote(s string) string {
	s = strings.Trim(strings.TrimSpace(s), `"`)
	if s == "" {
		return s
	}
	return `"` + s + `"`
}
