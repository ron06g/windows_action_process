package hotkeys

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf16"
)

// Variables reconnues dans le texte a saisir. Une autre accolade est
// laissee telle quelle : "{nom}" s'ecrit "{nom}".
const (
	VarDate      = "{date}"
	VarTime      = "{heure}"
	VarClipboard = "{presse-papier}"
)

// Expand developpe les variables du texte a saisir. clipboard n'est appele
// que si le texte reference le presse-papier.
func Expand(text string, now time.Time, clipboard func() (string, error)) (string, error) {
	if !strings.Contains(text, "{") {
		return text, nil
	}
	pairs := []string{
		VarDate, now.Format("02/01/2006"),
		VarTime, now.Format("15:04"),
	}
	if strings.Contains(text, VarClipboard) {
		clip := ""
		if clipboard != nil {
			var err error
			if clip, err = clipboard(); err != nil {
				return "", fmt.Errorf("lecture du presse-papier : %w", err)
			}
		}
		pairs = append(pairs, VarClipboard, clip)
	}
	// Remplacement en une passe : un presse-papier qui contiendrait "{date}"
	// est saisi tel quel.
	return strings.NewReplacer(pairs...).Replace(text), nil
}

// CRLF ramene les fins de ligne a CRLF, la convention du texte dans le
// presse-papier de Windows : un LF seul s'affiche sur une seule ligne dans
// les zones de texte classiques.
func CRLF(text string) string {
	if !strings.ContainsAny(text, "\r\n") {
		return text
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.ReplaceAll(text, "\n", "\r\n")
}

// Touches virtuelles emises pour les caracteres de commande.
const (
	VKReturn uint16 = 0x0D
	VKTab    uint16 = 0x09
)

// Stroke est une frappe a simuler : une touche virtuelle (Entree, Tab) quand
// VK est renseigne, sinon une unite UTF-16 transmise telle quelle a la
// fenetre, independamment de la disposition du clavier.
type Stroke struct {
	VK   uint16
	Unit uint16
}

// Strokes decoupe un texte en frappes. Les fins de ligne (CRLF, LF ou CR
// seul) deviennent une touche Entree, une tabulation la touche Tab : une
// unite de commande transmise telle quelle n'est pas comprise partout. Les
// autres caracteres de commande sont ignores ; un caractere hors du plan de
// base donne deux unites (paire de substitution).
func Strokes(text string) []Stroke {
	out := make([]Stroke, 0, len(text))
	prevCR := false
	for _, r := range text {
		switch {
		case r == '\r':
			out = append(out, Stroke{VK: VKReturn})
		case r == '\n':
			if !prevCR {
				out = append(out, Stroke{VK: VKReturn})
			}
		case r == '\t':
			out = append(out, Stroke{VK: VKTab})
		case r < ' ' || r == 0x7F:
		default:
			for _, u := range utf16.Encode([]rune{r}) {
				out = append(out, Stroke{Unit: u})
			}
		}
		prevCR = r == '\r'
	}
	return out
}
