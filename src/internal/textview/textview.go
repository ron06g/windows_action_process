// Package textview lit et ecrit les fichiers texte des visionneuses :
// detection et changement d'encodage, fins de ligne, comptages.
//
// La page ne manipule que du texte dont les lignes sont separees par "\n" ;
// l'encodage, la marque d'ordre des octets (BOM) et les fins de ligne
// d'origine sont retenus ici et restitues a l'enregistrement.
//
// Portable et teste. Les messages d'erreur sont affiches tels quels dans la
// page : ils sont accentues.
package textview

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Encoding designe un encodage pris en charge.
type Encoding string

const (
	Auto        Encoding = "auto"
	UTF8        Encoding = "utf-8"
	UTF16LE     Encoding = "utf-16le"
	UTF16BE     Encoding = "utf-16be"
	Windows1252 Encoding = "windows-1252"
	CP437       Encoding = "cp437"
)

// Choices sont les encodages proposes dans les fenetres, dans l'ordre.
var Choices = []Encoding{UTF8, Windows1252, CP437, UTF16LE, UTF16BE}

// Valid indique un encodage connu (Auto compris).
func (e Encoding) Valid() bool {
	switch e {
	case Auto, UTF8, UTF16LE, UTF16BE, Windows1252, CP437:
		return true
	}
	return false
}

// Label rend le libelle affiche d'un encodage.
func Label(e Encoding, bom bool) string {
	var s string
	switch e {
	case UTF8:
		s = "UTF-8"
	case UTF16LE:
		s = "UTF-16 LE"
	case UTF16BE:
		s = "UTF-16 BE"
	case Windows1252:
		s = "Windows-1252"
	case CP437:
		s = "CP437 (DOS)"
	default:
		s = "Détection automatique"
	}
	if bom && (e == UTF8 || e == UTF16LE || e == UTF16BE) {
		s += " avec BOM"
	}
	return s
}

// EOL est la convention de fin de ligne d'un fichier.
type EOL string

const (
	CRLF EOL = "crlf"
	LF   EOL = "lf"
	CR   EOL = "cr"
)

// Label rend le libelle affiche d'une fin de ligne.
func (e EOL) Label() string {
	switch e {
	case LF:
		return "LF"
	case CR:
		return "CR"
	default:
		return "CRLF"
	}
}

// Text est un fichier decode.
type Text struct {
	// Content : lignes separees par "\n", sans BOM.
	Content  string
	Encoding Encoding
	BOM      bool
	// EOL est la fin de ligne dominante (CRLF si le fichier n'en a aucune) ;
	// Mixed signale plusieurs conventions dans le meme fichier.
	EOL   EOL
	Mixed bool
	// Lossy : des octets invalides pour l'encodage choisi ont ete remplaces
	// par U+FFFD ; enregistrer les perdrait.
	Lossy bool
	// Binary : le fichier contient des octets nuls hors UTF-16, il n'est
	// vraisemblablement pas du texte.
	Binary bool
}

var (
	bomUTF8    = []byte{0xEF, 0xBB, 0xBF}
	bomUTF16LE = []byte{0xFF, 0xFE}
	bomUTF16BE = []byte{0xFE, 0xFF}
)

// Detect devine l'encodage d'un fichier : BOM s'il y en a un, sinon UTF-8
// s'il est valide, sinon Windows-1252 (le plus courant des fichiers
// Windows anciens). CP437 ne se devine pas : il est choisi pour les .nfo.
func Detect(raw []byte) (Encoding, bool) {
	switch {
	case bytes.HasPrefix(raw, bomUTF8):
		return UTF8, true
	case bytes.HasPrefix(raw, bomUTF16LE):
		return UTF16LE, true
	case bytes.HasPrefix(raw, bomUTF16BE):
		return UTF16BE, true
	case utf8.Valid(raw):
		return UTF8, false
	}
	return Windows1252, false
}

// Decode decode un fichier avec l'encodage demande (Auto : detecte). Une
// BOM presente est retiree et retenue, quel que soit l'encodage choisi.
func Decode(raw []byte, enc Encoding) (Text, error) {
	detected, bom := Detect(raw)
	if enc == Auto || enc == "" {
		enc = detected
	}
	if !enc.Valid() {
		return Text{}, fmt.Errorf("encodage inconnu : « %s »", enc)
	}
	t := Text{Encoding: enc}
	body := raw
	if bom && detected == enc {
		t.BOM = true
		switch enc {
		case UTF8:
			body = raw[len(bomUTF8):]
		default:
			body = raw[2:]
		}
	}

	var s string
	switch enc {
	case UTF8:
		s = string(body)
		if !utf8.ValidString(s) {
			s = strings.ToValidUTF8(s, "�")
			t.Lossy = true
		}
	case UTF16LE, UTF16BE:
		s, t.Lossy = decodeUTF16(body, enc == UTF16BE)
	case Windows1252:
		s = decodeCharmap(charmap.Windows1252, body)
	case CP437:
		s = decodeCharmap(charmap.CodePage437, body)
	}
	if enc != UTF16LE && enc != UTF16BE && bytes.IndexByte(body[:min(len(body), 8192)], 0) >= 0 {
		t.Binary = true
	}
	t.Content, t.EOL, t.Mixed = normalizeEOL(s)
	return t, nil
}

func decodeCharmap(cm *charmap.Charmap, b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(cm.DecodeByte(c))
	}
	return sb.String()
}

func decodeUTF16(b []byte, bigEndian bool) (string, bool) {
	lossy := len(b)%2 != 0
	units := make([]uint16, len(b)/2)
	for i := range units {
		if bigEndian {
			units[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
		} else {
			units[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
	}
	runes := utf16.Decode(units)
	for _, r := range runes {
		if r == unicode.ReplacementChar {
			lossy = true
			break
		}
	}
	return string(runes), lossy
}

// normalizeEOL ramene toutes les fins de ligne a "\n" et rend la convention
// dominante.
func normalizeEOL(s string) (string, EOL, bool) {
	crlf := strings.Count(s, "\r\n")
	cr := strings.Count(s, "\r") - crlf
	lf := strings.Count(s, "\n") - crlf
	kinds := 0
	for _, n := range []int{crlf, cr, lf} {
		if n > 0 {
			kinds++
		}
	}
	eol := CRLF
	switch {
	case lf > crlf && lf >= cr:
		eol = LF
	case cr > crlf && cr > lf:
		eol = CR
	}
	if crlf+cr > 0 {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
	}
	return s, eol, kinds > 1
}

// UnsupportedError signale un caractere que l'encodage choisi ne sait pas
// representer.
type UnsupportedError struct {
	Rune      rune
	Line, Col int
	Encoding  Encoding
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("le caractère « %c » (ligne %d, colonne %d) n'existe pas en %s",
		e.Rune, e.Line, e.Col, Label(e.Encoding, false))
}

// ErrBadEncoding signale un encodage d'enregistrement inconnu.
var ErrBadEncoding = errors.New("encodage d'enregistrement inconnu")

// Encode produit le contenu d'un fichier : lignes du texte jointes par la fin
// de ligne demandee, encodage et BOM.
func Encode(content string, enc Encoding, bom bool, eol EOL) ([]byte, error) {
	sep := "\r\n"
	switch eol {
	case LF:
		sep = "\n"
	case CR:
		sep = "\r"
	}
	content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	if sep != "\n" {
		content = strings.ReplaceAll(content, "\n", sep)
	}

	switch enc {
	case UTF8:
		if bom {
			return append(append([]byte{}, bomUTF8...), content...), nil
		}
		return []byte(content), nil
	case UTF16LE, UTF16BE:
		units := utf16.Encode([]rune(content))
		out := make([]byte, 0, 2*len(units)+2)
		if bom {
			if enc == UTF16LE {
				out = append(out, bomUTF16LE...)
			} else {
				out = append(out, bomUTF16BE...)
			}
		}
		for _, u := range units {
			if enc == UTF16LE {
				out = append(out, byte(u), byte(u>>8))
			} else {
				out = append(out, byte(u>>8), byte(u))
			}
		}
		return out, nil
	case Windows1252:
		return encodeCharmap(charmap.Windows1252, content, enc)
	case CP437:
		return encodeCharmap(charmap.CodePage437, content, enc)
	}
	return nil, ErrBadEncoding
}

func encodeCharmap(cm *charmap.Charmap, content string, enc Encoding) ([]byte, error) {
	out := make([]byte, 0, len(content))
	line, col := 1, 1
	for _, r := range content {
		b, ok := cm.EncodeRune(r)
		if !ok {
			return nil, &UnsupportedError{Rune: r, Line: line, Col: col, Encoding: enc}
		}
		out = append(out, b)
		if r == '\n' {
			line, col = line+1, 1
		} else if r != '\r' {
			col++
		}
	}
	return out, nil
}

// Counts rend le nombre de lignes et de mots d'un texte normalise.
func Counts(content string) (lines, words int) {
	if content == "" {
		return 0, 0
	}
	lines = strings.Count(content, "\n") + 1
	if strings.HasSuffix(content, "\n") {
		lines--
	}
	return lines, len(strings.Fields(content))
}
