// Package hotkeys gere les raccourcis clavier globaux : combinaisons,
// validation, texte a saisir (partie portable, testee partout), puis
// enregistrement aupres de Windows et simulation de la frappe (fichiers
// *_windows.go).
//
// Les messages d'erreur sont des libelles d'interface, affiches tels quels
// dans la page d'options : ils sont accentues.
package hotkeys

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Modificateurs, aux valeurs attendues par RegisterHotKey.
const (
	ModAlt   uint32 = 0x0001
	ModCtrl  uint32 = 0x0002
	ModShift uint32 = 0x0004
	ModWin   uint32 = 0x0008
)

// Combo est une combinaison telle que Windows l'enregistre : modificateurs et
// code de touche virtuelle. AltGr n'y figure pas : pour Windows, c'est
// Ctrl+Alt.
type Combo struct {
	Mods uint32
	VK   uint16
}

// Codes de touches virtuelles utilises par les regles de validite.
const (
	vkF1  = 0x70
	vkF12 = 0x7B
	vkF24 = 0x87
)

// keyNames donne le nom canonique (ecrit dans config.json) des touches qui ne
// sont ni lettres, ni chiffres, ni touches de fonction, ni pave numerique.
// Les touches de ponctuation (Oem*) dependent de la disposition du clavier :
// leur nom designe la touche physique, pas le caractere.
var keyNames = map[uint16]string{
	0x08: "Backspace", 0x09: "Tab", 0x0C: "Clear", 0x0D: "Enter", 0x13: "Pause",
	0x14: "CapsLock", 0x1B: "Escape", 0x20: "Space", 0x21: "PageUp", 0x22: "PageDown",
	0x23: "End", 0x24: "Home", 0x25: "Left", 0x26: "Up", 0x27: "Right", 0x28: "Down",
	0x2C: "PrintScreen", 0x2D: "Insert", 0x2E: "Delete", 0x5D: "Apps", 0x5F: "Sleep",
	0x6A: "NumMultiply", 0x6B: "NumAdd", 0x6C: "NumSeparator", 0x6D: "NumSubtract",
	0x6E: "NumDecimal", 0x6F: "NumDivide", 0x90: "NumLock", 0x91: "ScrollLock",
	0xA6: "BrowserBack", 0xA7: "BrowserForward", 0xA8: "BrowserRefresh", 0xA9: "BrowserStop",
	0xAA: "BrowserSearch", 0xAB: "BrowserFavorites", 0xAC: "BrowserHome",
	0xAD: "VolumeMute", 0xAE: "VolumeDown", 0xAF: "VolumeUp",
	0xB0: "MediaNext", 0xB1: "MediaPrevious", 0xB2: "MediaStop", 0xB3: "MediaPlayPause",
	0xB4: "LaunchMail", 0xB5: "LaunchMedia", 0xB6: "LaunchApp1", 0xB7: "LaunchApp2",
	0xBA: "Oem1", 0xBB: "OemPlus", 0xBC: "OemComma", 0xBD: "OemMinus", 0xBE: "OemPeriod",
	0xBF: "Oem2", 0xC0: "Oem3", 0xDB: "Oem4", 0xDC: "Oem5", 0xDD: "Oem6", 0xDE: "Oem7",
	0xDF: "Oem8", 0xE2: "Oem102",
}

// frenchNames donne le libelle affiche des memes touches.
var frenchNames = map[uint16]string{
	0x08: "Retour arrière", 0x09: "Tab", 0x0C: "Effacer", 0x0D: "Entrée", 0x13: "Pause",
	0x14: "Verr. maj", 0x1B: "Échap", 0x20: "Espace", 0x21: "Page préc.", 0x22: "Page suiv.",
	0x23: "Fin", 0x24: "Début", 0x25: "←", 0x26: "↑", 0x27: "→", 0x28: "↓",
	0x2C: "Impr. écran", 0x2D: "Inser", 0x2E: "Suppr", 0x5D: "Menu", 0x5F: "Veille",
	0x6A: "Pavé *", 0x6B: "Pavé +", 0x6C: "Pavé sép.", 0x6D: "Pavé -", 0x6E: "Pavé .",
	0x6F: "Pavé /", 0x90: "Verr. num", 0x91: "Arrêt défil",
	0xA6: "Précédent", 0xA7: "Suivant", 0xA8: "Actualiser", 0xA9: "Arrêter",
	0xAA: "Rechercher", 0xAB: "Favoris", 0xAC: "Accueil",
	0xAD: "Muet", 0xAE: "Volume -", 0xAF: "Volume +",
	0xB0: "Piste suivante", 0xB1: "Piste précédente", 0xB2: "Stop", 0xB3: "Lecture/Pause",
	0xB4: "Courrier", 0xB5: "Média", 0xB6: "Appli 1", 0xB7: "Appli 2",
}

var namesToVK = func() map[string]uint16 {
	m := make(map[string]uint16, len(keyNames))
	for vk, n := range keyNames {
		m[strings.ToLower(n)] = vk
	}
	return m
}()

// isModifierKey designe les touches qui ne peuvent etre que des
// modificateurs : Maj, Ctrl, Alt et Windows, gauche ou droite.
func isModifierKey(vk uint16) bool {
	switch {
	case vk >= 0x10 && vk <= 0x12, vk == 0x5B, vk == 0x5C, vk >= 0xA0 && vk <= 0xA5:
		return true
	}
	return false
}

// KeyName rend le nom canonique d'une touche.
func KeyName(vk uint16) string {
	switch {
	case vk >= '0' && vk <= '9', vk >= 'A' && vk <= 'Z':
		return string(rune(vk))
	case vk >= 0x60 && vk <= 0x69:
		return "Num" + string(rune('0'+vk-0x60))
	case vk >= vkF1 && vk <= vkF24:
		return "F" + strconv.Itoa(int(vk-vkF1+1))
	}
	if n, ok := keyNames[vk]; ok {
		return n
	}
	return fmt.Sprintf("VK_%02X", vk)
}

// parseKey reconnait un nom canonique de touche (casse indifferente).
func parseKey(s string) (uint16, bool) {
	l := strings.ToLower(s)
	switch {
	case len(s) == 1 && (s[0] >= '0' && s[0] <= '9'):
		return uint16(s[0]), true
	case len(l) == 1 && l[0] >= 'a' && l[0] <= 'z':
		return uint16(l[0] - 'a' + 'A'), true
	case len(l) == 4 && strings.HasPrefix(l, "num") && l[3] >= '0' && l[3] <= '9':
		return uint16(0x60 + l[3] - '0'), true
	case len(l) >= 2 && l[0] == 'f':
		if n, err := strconv.Atoi(l[1:]); err == nil && n >= 1 && n <= 24 {
			return uint16(vkF1 + n - 1), true
		}
	case strings.HasPrefix(l, "vk_"):
		if n, err := strconv.ParseUint(l[3:], 16, 8); err == nil && n > 0 {
			return uint16(n), true
		}
	}
	vk, ok := namesToVK[l]
	return vk, ok
}

// ParseCombo lit une combinaison au format canonique ("Ctrl+Alt+Win+0"). Les
// modificateurs sont acceptes dans n'importe quel ordre, sans distinction de
// casse ("Control" et "Maj" compris) ; la touche vient en dernier.
func ParseCombo(s string) (Combo, error) {
	parts := strings.Split(s, "+")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) == 0 || parts[len(parts)-1] == "" {
		return Combo{}, fmt.Errorf("combinaison incomplète : « %s »", s)
	}
	var c Combo
	for _, p := range parts[:len(parts)-1] {
		switch strings.ToLower(p) {
		case "ctrl", "control":
			c.Mods |= ModCtrl
		case "alt":
			c.Mods |= ModAlt
		case "shift", "maj":
			c.Mods |= ModShift
		case "win":
			c.Mods |= ModWin
		default:
			return Combo{}, fmt.Errorf("modificateur inconnu « %s » dans « %s »", p, s)
		}
	}
	vk, ok := parseKey(parts[len(parts)-1])
	if !ok {
		return Combo{}, fmt.Errorf("touche inconnue « %s » dans « %s »", parts[len(parts)-1], s)
	}
	c.VK = vk
	return c, nil
}

// String ecrit la combinaison au format canonique, modificateurs dans un
// ordre fixe : deux saisies equivalentes donnent le meme texte.
func (c Combo) String() string {
	var b strings.Builder
	for _, m := range []struct {
		bit  uint32
		name string
	}{{ModCtrl, "Ctrl"}, {ModAlt, "Alt"}, {ModShift, "Shift"}, {ModWin, "Win"}} {
		if c.Mods&m.bit != 0 {
			b.WriteString(m.name)
			b.WriteByte('+')
		}
	}
	b.WriteString(KeyName(c.VK))
	return b.String()
}

// standalone designe les touches utilisables sans Ctrl, Alt ni Win : elles ne
// servent pas a la saisie de texte, les detourner ne gene pas la frappe.
func standalone(vk uint16) bool {
	switch {
	case vk >= vkF1 && vk <= vkF24:
		return true
	case vk >= 0xA6 && vk <= 0xB7: // navigateur, volume, media, lancement
		return true
	case vk == 0x13, vk == 0x2C, vk == 0x91, vk == 0x5F: // Pause, Impr. ecran, Arret defil, Veille
		return true
	}
	return false
}

// Erreurs de validite d'une combinaison.
var (
	ErrModifierOnly = errors.New("il manque une touche en plus des modificateurs")
	ErrNeedModifier = errors.New("ajoutez Ctrl, Alt ou Win : sans eux, la touche ne pourrait plus servir à écrire")
	ErrF12Reserved  = errors.New("F12 seule est réservée par Windows au débogueur")
)

// Check applique les regles de validite d'une combinaison, avant meme de la
// proposer a Windows.
func (c Combo) Check() error {
	switch {
	case c.VK == 0 || c.VK > 0xFE || c.VK <= 0x06:
		return fmt.Errorf("touche invalide (code %d)", c.VK)
	case isModifierKey(c.VK):
		return ErrModifierOnly
	case c.Mods&(ModCtrl|ModAlt|ModWin) == 0 && c.VK == vkF12:
		return ErrF12Reserved
	case c.Mods&(ModCtrl|ModAlt|ModWin) == 0 && !standalone(c.VK):
		return ErrNeedModifier
	}
	return nil
}

// ShellReserved designe les combinaisons que l'Explorateur intercepte meme
// quand RegisterHotKey les accepte : Win et un chiffre de la rangee
// superieure, avec n'importe quels autres modificateurs (raccourcis de la
// barre des taches). Constate : Ctrl+Alt+Win+0, soit Ctrl+Win+AltGr+@ sur un
// clavier AZERTY, s'enregistre puis ne se declenche jamais. Ces combinaisons
// passent par un crochet clavier bas niveau, appele avant l'Explorateur.
func (c Combo) ShellReserved() bool {
	return c.Mods&ModWin != 0 && c.VK >= '0' && c.VK <= '9'
}

// DisplayKey rend le libelle affiche d'une touche. charOf, s'il est fourni,
// donne le caractere produit par une touche de ponctuation sur le clavier
// courant (0 s'il n'y en a pas) ; sans lui, le nom canonique est affiche.
func DisplayKey(vk uint16, charOf func(uint16) rune) string {
	if n, ok := frenchNames[vk]; ok {
		return n
	}
	if vk >= 0x60 && vk <= 0x69 {
		return "Pavé " + string(rune('0'+vk-0x60))
	}
	if keyNames[vk] != "" && charOf != nil {
		if r := charOf(vk); r > ' ' {
			return strings.ToUpper(string(r))
		}
	}
	return KeyName(vk)
}

// DisplayLabel compose le libelle affiche d'une combinaison, dans l'ordre
// des touches d'un clavier : Ctrl, Win, Alt, Maj. Sert quand le fichier ne
// porte pas le libelle tape par l'utilisateur.
func DisplayLabel(c Combo, charOf func(uint16) rune) string {
	var parts []string
	if c.Mods&ModCtrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if c.Mods&ModWin != 0 {
		parts = append(parts, "Win")
	}
	if c.Mods&ModAlt != 0 {
		parts = append(parts, "Alt")
	}
	if c.Mods&ModShift != 0 {
		parts = append(parts, "Maj")
	}
	parts = append(parts, DisplayKey(c.VK, charOf))
	return strings.Join(parts, "+")
}
