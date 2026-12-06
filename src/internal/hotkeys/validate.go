package hotkeys

import (
	"fmt"
	"strings"

	"procwatch/internal/config"
)

// Status est l'etat d'enregistrement d'un raccourci aupres de Windows, tel
// que la page d'options l'affiche.
type Status struct {
	// Etat vaut ok ou erreur.
	Etat  string `json:"etat"`
	Texte string `json:"texte,omitempty"`
}

// CapturedKey est une combinaison interceptee pendant sa saisie dans les
// options, faute de pouvoir parvenir a la page (voir Combo.ShellReserved).
// Elle porte ce dont la page a besoin pour la traiter comme une frappe :
// modificateurs vus par Windows, touche, libelles des modificateurs tels que
// tapes (AltGr compris) et caractere produit.
type CapturedKey struct {
	Ctrl      bool     `json:"ctrl"`
	Alt       bool     `json:"alt"`
	Shift     bool     `json:"shift"`
	Win       bool     `json:"win"`
	VK        uint16   `json:"vk"`
	Libelles  []string `json:"libelles"`
	Caractere string   `json:"caractere"`
}

// Name rend le nom d'un raccourci dans les messages : le libelle tape par
// l'utilisateur, a defaut la combinaison.
func Name(h config.Hotkey) string {
	if h.Label != "" {
		return h.Label
	}
	if h.Keys != "" {
		return h.Keys
	}
	return h.ID
}

// Validate verifie une liste de raccourcis avant enregistrement et rend la
// liste avec les combinaisons au format canonique. Contrairement a
// config.Normalize, rien n'est corrige en silence : la premiere erreur est
// rendue, pour etre affichee dans la page.
func Validate(items []config.Hotkey) ([]config.Hotkey, error) {
	out := make([]config.Hotkey, 0, len(items))
	used := map[string]bool{} // combinaisons des raccourcis actifs
	for _, h := range items {
		name := Name(h)
		c, err := ParseCombo(h.Keys)
		if err != nil {
			return nil, fmt.Errorf("raccourci « %s » : %w", name, err)
		}
		if err := c.Check(); err != nil {
			return nil, fmt.Errorf("raccourci « %s » : %w", name, err)
		}
		h.Keys = c.String()

		switch h.Kind {
		case config.HotkeyRun:
			if strings.TrimSpace(h.Command) == "" {
				return nil, fmt.Errorf("raccourci « %s » : la commande à lancer est vide", name)
			}
		case config.HotkeyType:
			if h.Text == "" {
				return nil, fmt.Errorf("raccourci « %s » : le texte à saisir est vide", name)
			}
			if h.Method != "" && h.Method != config.TypeKeystrokes && h.Method != config.TypePaste {
				return nil, fmt.Errorf("raccourci « %s » : méthode de saisie inconnue « %s »", name, h.Method)
			}
		case config.HotkeyAction:
			if !h.Action.Known() {
				return nil, fmt.Errorf("raccourci « %s » : action inconnue « %s »", name, h.Action)
			}
		default:
			return nil, fmt.Errorf("raccourci « %s » : type d'action inconnu « %s »", name, h.Kind)
		}

		// Deux raccourcis actifs sur la meme combinaison : Windows n'en
		// accepterait qu'un, l'autre resterait muet sans raison apparente.
		if h.Enabled {
			if used[h.Keys] {
				return nil, fmt.Errorf("deux raccourcis actifs utilisent « %s » : désactivez ou modifiez l'un d'eux", name)
			}
			used[h.Keys] = true
		}
		out = append(out, h)
	}
	return out, nil
}
