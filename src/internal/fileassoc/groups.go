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

// Group est un ensemble d'extensions ouvertes par la meme visionneuse.
type Group struct {
	ID          string
	Exts        []string
	ProgID      string
	Description string
}

// Groups sont les types de fichiers que ProcWatch propose d'ouvrir.
var Groups = []Group{
	{ID: "md", Exts: []string{".md", ".markdown"}, ProgID: "ProcWatch.md", Description: "Document Markdown"},
	{ID: "json", Exts: []string{".json"}, ProgID: "ProcWatch.json", Description: "Fichier JSON"},
	{ID: "txt", Exts: []string{".txt"}, ProgID: "ProcWatch.txt", Description: "Document texte"},
	{ID: "nfo", Exts: []string{".nfo"}, ProgID: "ProcWatch.nfo", Description: "Fichier NFO"},
}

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
