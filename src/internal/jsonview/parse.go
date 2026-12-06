// Package jsonview analyse le JSON des visionneuses : validation avec la
// position et l'explication de l'erreur (en francais), correction proposee,
// vue lisible avec replis, arborescence, statistiques, mise en forme.
//
// L'analyseur est ecrit ici plutot qu'emprunte a encoding/json : celui-ci ne
// rend qu'un decalage d'octets et un message anglais sans contexte
// ("invalid character '\"' after object key:value pair"), quand l'utilisateur
// a besoin de « virgule attendue apres la valeur de « name » (ligne 14) » et
// d'un bouton qui l'ajoute.
//
// Portable et teste. Les messages sont des libelles d'interface : accentues.
package jsonview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Kind est la nature d'une valeur JSON.
type Kind string

const (
	Object Kind = "objet"
	Array  Kind = "tableau"
	String Kind = "chaine"
	Number Kind = "nombre"
	Bool   Kind = "booleen"
	Null   Kind = "null"
)

// Node est une valeur du document.
type Node struct {
	Kind Kind
	// Key et KeyRaw : cle de la valeur dans l'objet parent, decodee et telle
	// qu'ecrite (guillemets et echappements compris).
	Key, KeyRaw string
	// Raw est le texte source d'une valeur simple.
	Raw      string
	Children []*Node
	// Start est le debut de la valeur (de sa cle, dans un objet) ; End, la
	// fin de la valeur. Decalages en octets dans le texte source.
	Start, End int
	// Line est la ligne (a partir de 1) de Start ; PrettyLine, celle de la
	// valeur dans la vue lisible (renseignee par Format).
	Line, PrettyLine int
	// DupKey : la cle figure deja plus haut dans le meme objet.
	DupKey bool
}

// Fix est une correction proposee pour une erreur : inserer un texte, ou
// supprimer des caracteres, a une position (ligne et colonne a partir de 1,
// colonne comptee en unites UTF-16 comme dans la page).
type Fix struct {
	Line   int    `json:"ligne"`
	Col    int    `json:"colonne"`
	Insert string `json:"inserer,omitempty"`
	Delete int    `json:"supprimer,omitempty"`
	Label  string `json:"libelle"`
}

// SyntaxError est une erreur d'analyse, positionnee.
type SyntaxError struct {
	Line    int    `json:"ligne"`
	Col     int    `json:"colonne"`
	Message string `json:"message"`
	Fix     *Fix   `json:"correction,omitempty"`
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("ligne %d, colonne %d : %s", e.Line, e.Col, e.Message)
}

// maxDepth borne l'imbrication : au-dela, la pile d'appels de l'analyseur
// grossirait sans limite sur un fichier hostile.
const maxDepth = 1000

type parser struct {
	s     string
	i     int
	lines []int // debut de chaque ligne
	depth int
}

// Parse analyse un document JSON.
func Parse(text string) (*Node, *SyntaxError) {
	p := &parser{s: text, lines: lineStarts(text)}
	p.ws()
	if p.i >= len(p.s) {
		return nil, p.fail(p.i, "document vide : une valeur JSON est attendue", nil)
	}
	root, err := p.value("")
	if err != nil {
		return nil, err
	}
	p.ws()
	if p.i < len(p.s) {
		return nil, p.fail(p.i, "contenu inattendu après la fin du document : un seul élément racine est permis", nil)
	}
	p.setLines(root)
	return root, nil
}

func lineStarts(s string) []int {
	starts := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// pos convertit un decalage en ligne et colonne (unites UTF-16).
func (p *parser) pos(off int) (int, int) {
	l := sort.Search(len(p.lines), func(i int) bool { return p.lines[i] > off }) - 1
	col := 1
	for _, r := range p.s[p.lines[l]:min(off, len(p.s))] {
		col += utf16.RuneLen(r)
	}
	return l + 1, col
}

func (p *parser) line(off int) int {
	return sort.Search(len(p.lines), func(i int) bool { return p.lines[i] > off })
}

func (p *parser) fail(off int, msg string, fix *Fix) *SyntaxError {
	l, c := p.pos(off)
	return &SyntaxError{Line: l, Col: c, Message: msg, Fix: fix}
}

func (p *parser) fixAt(off int, insert string, del int, label string) *Fix {
	l, c := p.pos(off)
	return &Fix{Line: l, Col: c, Insert: insert, Delete: del, Label: label}
}

func (p *parser) setLines(n *Node) {
	n.Line = p.line(n.Start)
	for _, c := range n.Children {
		p.setLines(c)
	}
}

func (p *parser) ws() {
	for p.i < len(p.s) {
		switch p.s[p.i] {
		case ' ', '\t', '\n', '\r':
			p.i++
		default:
			return
		}
	}
}

func isWordByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c >= 0x80
}

func (p *parser) word(off int) string {
	end := off
	for end < len(p.s) && isWordByte(p.s[end]) && end-off < 40 {
		end++
	}
	return p.s[off:end]
}

// unexpected explique un caractere inattendu ; ctx precise ce qui etait
// attendu.
func (p *parser) unexpected(off int, ctx string) *SyntaxError {
	if off >= len(p.s) {
		return p.fail(off, "fin du fichier inattendue : "+ctx, nil)
	}
	c := p.s[off]
	switch {
	case c == '/' && off+1 < len(p.s) && (p.s[off+1] == '/' || p.s[off+1] == '*'):
		return p.fail(off, "les commentaires ne sont pas permis en JSON", nil)
	case c == '\'':
		return p.fail(off, "les chaînes s'écrivent entre guillemets doubles (\"), pas entre apostrophes", nil)
	case c >= 0x80:
		r, _ := utf8.DecodeRuneInString(p.s[off:])
		if unicode.IsSpace(r) || !unicode.IsGraphic(r) || r == 0xFEFF {
			return p.fail(off, fmt.Sprintf("caractère invisible U+%04X inattendu : seuls l'espace, la tabulation et les fins de ligne séparent les éléments", r), nil)
		}
		return p.fail(off, fmt.Sprintf("caractère inattendu « %c » : %s", r, ctx), nil)
	case isWordByte(c):
		return p.fail(off, fmt.Sprintf("« %s » inattendu : %s", p.word(off), ctx), nil)
	}
	return p.fail(off, fmt.Sprintf("caractère inattendu « %c » : %s", c, ctx), nil)
}

func isValueStart(c byte) bool {
	switch c {
	case '{', '[', '"', '-', 't', 'f', 'n':
		return true
	}
	return c >= '0' && c <= '9'
}

func (p *parser) value(ctx string) (*Node, *SyntaxError) {
	p.ws()
	if p.i >= len(p.s) {
		return nil, p.fail(p.i, "fin du fichier inattendue : valeur attendue"+ctx, nil)
	}
	switch c := p.s[p.i]; {
	case c == '{':
		return p.object()
	case c == '[':
		return p.array()
	case c == '"':
		start := p.i
		_, raw, err := p.str()
		if err != nil {
			return nil, err
		}
		return &Node{Kind: String, Raw: raw, Start: start, End: p.i}, nil
	case c == '-' || c >= '0' && c <= '9':
		return p.number()
	case c == '}' || c == ']':
		return nil, p.fail(p.i, fmt.Sprintf("valeur attendue%s avant « %c »", ctx, c), nil)
	case c == ',':
		return nil, p.fail(p.i, "valeur attendue"+ctx+" avant la virgule", nil)
	case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		return p.literal()
	}
	return nil, p.unexpected(p.i, "valeur attendue"+ctx)
}

func (p *parser) literal() (*Node, *SyntaxError) {
	start := p.i
	w := p.word(start)
	var kind Kind
	switch w {
	case "true", "false":
		kind = Bool
	case "null":
		kind = Null
	default:
		switch strings.ToLower(w) {
		case "true", "false", "null":
			return nil, p.fail(start, fmt.Sprintf("« %s » s'écrit en minuscules : %s", w, strings.ToLower(w)), nil)
		}
		return nil, p.fail(start, fmt.Sprintf("« %s » n'est pas une valeur JSON : chaîne entre guillemets, nombre, true, false ou null attendu", w), nil)
	}
	p.i += len(w)
	return &Node{Kind: kind, Raw: w, Start: start, End: p.i}, nil
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func (p *parser) number() (*Node, *SyntaxError) {
	start := p.i
	bad := func() *SyntaxError {
		end := p.i
		for end < len(p.s) && (isWordByte(p.s[end]) || p.s[end] == '.' || p.s[end] == '-' || p.s[end] == '+') {
			end++
		}
		return p.fail(start, fmt.Sprintf("nombre invalide « %s »", p.s[start:end]), nil)
	}
	if p.s[p.i] == '-' {
		p.i++
	}
	switch {
	case p.i < len(p.s) && p.s[p.i] == '0':
		p.i++
	case p.i < len(p.s) && isDigit(p.s[p.i]):
		for p.i < len(p.s) && isDigit(p.s[p.i]) {
			p.i++
		}
	default:
		return nil, bad()
	}
	if p.i < len(p.s) && p.s[p.i] == '.' {
		p.i++
		if p.i >= len(p.s) || !isDigit(p.s[p.i]) {
			return nil, bad()
		}
		for p.i < len(p.s) && isDigit(p.s[p.i]) {
			p.i++
		}
	}
	if p.i < len(p.s) && (p.s[p.i] == 'e' || p.s[p.i] == 'E') {
		p.i++
		if p.i < len(p.s) && (p.s[p.i] == '+' || p.s[p.i] == '-') {
			p.i++
		}
		if p.i >= len(p.s) || !isDigit(p.s[p.i]) {
			return nil, bad()
		}
		for p.i < len(p.s) && isDigit(p.s[p.i]) {
			p.i++
		}
	}
	// "01", "1.2.3", "12px" : le nombre ne s'arrete pas sur un separateur.
	if p.i < len(p.s) && (isWordByte(p.s[p.i]) || p.s[p.i] == '.') {
		return nil, bad()
	}
	return &Node{Kind: Number, Raw: p.s[start:p.i], Start: start, End: p.i}, nil
}

// str lit une chaine et la rend decodee et telle qu'ecrite.
func (p *parser) str() (string, string, *SyntaxError) {
	start := p.i
	p.i++
	escaped := false
	for p.i < len(p.s) {
		c := p.s[p.i]
		switch {
		case c == '"':
			p.i++
			raw := p.s[start:p.i]
			if !escaped {
				return raw[1 : len(raw)-1], raw, nil
			}
			var dec string
			if err := json.Unmarshal([]byte(raw), &dec); err != nil {
				return "", "", p.fail(start, "chaîne invalide", nil)
			}
			return dec, raw, nil
		case c == '\\':
			escaped = true
			if p.i+1 >= len(p.s) {
				p.i++
				continue
			}
			switch e := p.s[p.i+1]; e {
			case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
				p.i += 2
			case 'u':
				for k := 2; k < 6; k++ {
					if p.i+k >= len(p.s) || !strings.ContainsRune("0123456789abcdefABCDEF", rune(p.s[p.i+k])) {
						return "", "", p.fail(p.i, "séquence \\u incomplète : quatre chiffres hexadécimaux attendus (\\u00e9)", nil)
					}
				}
				p.i += 6
			default:
				r, _ := utf8.DecodeRuneInString(p.s[p.i+1:])
				return "", "", p.fail(p.i, fmt.Sprintf("séquence d'échappement invalide « \\%c » : seules \\\" \\\\ \\/ \\b \\f \\n \\r \\t et \\u sont permises", r), nil)
			}
		case c == '\n' || c == '\r':
			return "", "", p.fail(start, "guillemet fermant manquant pour cette chaîne",
				p.fixAt(p.i, `"`, 0, "Fermer la chaîne"))
		case c < 0x20:
			return "", "", p.fail(p.i, "caractère de contrôle interdit dans une chaîne : écrivez \\t, \\n…", nil)
		default:
			p.i++
		}
	}
	return "", "", p.fail(start, "guillemet fermant manquant pour cette chaîne", p.fixAt(len(p.s), `"`, 0, "Fermer la chaîne"))
}

// ligneRef precise la ligne d'un element quand l'erreur est signalee plus
// bas : « (ligne 14) ».
func (p *parser) lineRef(at, ref int) string {
	if p.line(at) != p.line(ref) {
		return fmt.Sprintf(" (ligne %d)", p.line(ref))
	}
	return ""
}

func (p *parser) enter() *SyntaxError {
	p.depth++
	if p.depth > maxDepth {
		return p.fail(p.i, fmt.Sprintf("imbrication trop profonde (plus de %d niveaux)", maxDepth), nil)
	}
	return nil
}

func (p *parser) object() (*Node, *SyntaxError) {
	start := p.i
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	p.i++
	n := &Node{Kind: Object, Start: start}
	seen := map[string]bool{}
	lastComma := -1
	p.ws()
	if p.i < len(p.s) && p.s[p.i] == '}' {
		p.i++
		n.End = p.i
		return n, nil
	}
	missing := func() *SyntaxError {
		return p.fail(p.i, fmt.Sprintf("fin du fichier inattendue : « } » manquant pour l'objet ouvert ligne %d", p.line(start)),
			p.fixAt(len(p.s), "}", 0, "Fermer l'objet"))
	}
	for {
		p.ws()
		if p.i >= len(p.s) {
			return nil, missing()
		}
		c := p.s[p.i]
		if c == '}' && lastComma >= 0 {
			return nil, p.fail(lastComma, "virgule en trop avant « } »", p.fixAt(lastComma, "", 1, "Retirer la virgule"))
		}
		if c != '"' {
			switch {
			case c == '\'':
				return nil, p.fail(p.i, "les clés s'écrivent entre guillemets doubles (\"), pas entre apostrophes", nil)
			case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_':
				return nil, p.fail(p.i, fmt.Sprintf("la clé « %s » doit être entre guillemets doubles", p.word(p.i)), nil)
			}
			return nil, p.unexpected(p.i, "clé entre guillemets doubles attendue")
		}
		keyStart := p.i
		key, keyRaw, err := p.str()
		if err != nil {
			return nil, err
		}
		keyEnd := p.i
		p.ws()
		if p.i >= len(p.s) {
			return nil, missing()
		}
		if p.s[p.i] != ':' {
			var fix *Fix
			if isValueStart(p.s[p.i]) {
				fix = p.fixAt(keyEnd, ":", 0, "Ajouter les deux-points")
			}
			return nil, p.fail(p.i, fmt.Sprintf("deux-points attendu après la clé « %s »", key), fix)
		}
		p.i++
		v, err := p.value(fmt.Sprintf(" pour la clé « %s »", key))
		if err != nil {
			return nil, err
		}
		v.Key, v.KeyRaw, v.Start = key, keyRaw, keyStart
		v.DupKey = seen[key]
		seen[key] = true
		n.Children = append(n.Children, v)
		valueEnd := p.i
		p.ws()
		if p.i >= len(p.s) {
			return nil, missing()
		}
		switch c := p.s[p.i]; {
		case c == ',':
			lastComma = p.i
			p.i++
		case c == '}':
			p.i++
			n.End = p.i
			return n, nil
		case isValueStart(c):
			return nil, p.fail(p.i, fmt.Sprintf("virgule attendue après la valeur de « %s »%s", key, p.lineRef(p.i, valueEnd)),
				p.fixAt(valueEnd, ",", 0, "Ajouter la virgule"))
		case c == ']':
			return nil, p.fail(p.i, fmt.Sprintf("« ] » inattendu : l'objet ouvert ligne %d se ferme par « } »", p.line(start)), nil)
		default:
			return nil, p.unexpected(p.i, fmt.Sprintf("virgule ou « } » attendu après la valeur de « %s »", key))
		}
	}
}

func (p *parser) array() (*Node, *SyntaxError) {
	start := p.i
	if err := p.enter(); err != nil {
		return nil, err
	}
	defer func() { p.depth-- }()
	p.i++
	n := &Node{Kind: Array, Start: start}
	lastComma := -1
	p.ws()
	if p.i < len(p.s) && p.s[p.i] == ']' {
		p.i++
		n.End = p.i
		return n, nil
	}
	missing := func() *SyntaxError {
		return p.fail(p.i, fmt.Sprintf("fin du fichier inattendue : « ] » manquant pour le tableau ouvert ligne %d", p.line(start)),
			p.fixAt(len(p.s), "]", 0, "Fermer le tableau"))
	}
	for {
		p.ws()
		if p.i >= len(p.s) {
			return nil, missing()
		}
		if p.s[p.i] == ']' && lastComma >= 0 {
			return nil, p.fail(lastComma, "virgule en trop avant « ] »", p.fixAt(lastComma, "", 1, "Retirer la virgule"))
		}
		v, err := p.value(fmt.Sprintf(" (élément [%d])", len(n.Children)))
		if err != nil {
			return nil, err
		}
		n.Children = append(n.Children, v)
		valueEnd := p.i
		p.ws()
		if p.i >= len(p.s) {
			return nil, missing()
		}
		switch c := p.s[p.i]; {
		case c == ',':
			lastComma = p.i
			p.i++
		case c == ']':
			p.i++
			n.End = p.i
			return n, nil
		case isValueStart(c):
			return nil, p.fail(p.i, fmt.Sprintf("virgule attendue après l'élément [%d]%s", len(n.Children)-1, p.lineRef(p.i, valueEnd)),
				p.fixAt(valueEnd, ",", 0, "Ajouter la virgule"))
		case c == '}':
			return nil, p.fail(p.i, fmt.Sprintf("« } » inattendu : le tableau ouvert ligne %d se ferme par « ] »", p.line(start)), nil)
		default:
			return nil, p.unexpected(p.i, fmt.Sprintf("virgule ou « ] » attendu après l'élément [%d]", len(n.Children)-1))
		}
	}
}
