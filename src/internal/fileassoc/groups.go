// Package fileassoc inscrit ProcWatch dans « Ouvrir avec » de l'explorateur
// pour les fichiers de ses visionneuses, sous HKEY_CURRENT_USER uniquement :
// aucune elevation.
//
// Windows protege le choix de l'application par defaut : une application ne
// peut pas se l'attribuer. ProcWatch ouvre alors la page « Applications par
// defaut » des parametres, ou l'utilisateur confirme. Exception : une
// extension pour laquelle l'utilisateur n'a encore fait aucun choix peut
// etre associee directement.
//
// Ce fichier, portable, decrit les groupes d'extensions ; l'ecriture du
// registre vit dans fileassoc_windows.go.
package fileassoc

import (
	"fmt"

	"procwatch/assets"
)

// Group est un ensemble d'extensions ouvertes par la meme visionneuse.
type Group struct {
	ID          string
	Exts        []string
	ProgID      string
	Description string
	// Icon est le rang de l'icone du type dans l'executable (assets).
	Icon int
}

// Groups sont les types de fichiers que ProcWatch propose d'ouvrir.
var Groups = []Group{
	{ID: "md", Exts: []string{".md", ".markdown"}, ProgID: "ProcWatch.md", Description: "Document Markdown", Icon: assets.IconMarkdown},
	{ID: "json", Exts: []string{".json"}, ProgID: "ProcWatch.json", Description: "Fichier JSON", Icon: assets.IconJSON},
	{ID: "txt", Exts: []string{".txt"}, ProgID: "ProcWatch.txt", Description: "Document texte", Icon: assets.IconText},
	{ID: "nfo", Exts: []string{".nfo"}, ProgID: "ProcWatch.nfo", Description: "Fichier NFO", Icon: assets.IconNFO},
}

// IconValue rend la valeur DefaultIcon d'un groupe : l'executable et le rang
// de l'icone du type.
func IconValue(g Group, exe string) string { return fmt.Sprintf(`"%s",%d`, exe, g.Icon) }

// Find rend le groupe d'identifiant id.
func Find(id string) (Group, bool) {
	for _, g := range Groups {
		if g.ID == id {
			return g, true
		}
	}
	return Group{}, false
}

// State est l'etat d'un groupe, tel que la page d'options l'affiche.
type State struct {
	// Proposed : ProcWatch figure dans « Ouvrir avec » pour ces fichiers.
	Proposed bool `json:"proposee"`
	// Default : ProcWatch est l'application par defaut de la premiere
	// extension du groupe.
	Default bool `json:"defaut"`
}

// AppName est le nom d'inscription de ProcWatch (RegisteredApplications,
// lien vers la page des parametres).
const AppName = "ProcWatch"

// SettingsURI ouvre la page des applications par defaut de ProcWatch.
const SettingsURI = "ms-settings:defaultapps?registeredAppUser=" + AppName

// Command rend la commande d'ouverture d'un fichier.
func Command(exe string) string { return `"` + exe + `" "%1"` }
