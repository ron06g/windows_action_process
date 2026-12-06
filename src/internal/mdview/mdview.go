// Package mdview rend le Markdown des visionneuses en HTML (goldmark, avec
// les extensions GitHub : tableaux, listes de taches, texte barre, liens
// automatiques).
//
// Le HTML brut du document n'est jamais recopie : un .md venu d'un dossier
// partage ne peut pas injecter de script. Chaque bloc porte data-line (sa
// ligne source, a partir de 1) pour le defilement synchronise. Les images
// distantes ne sont pas chargees (aucune requete reseau) ; les images
// locales passent par une adresse fournie par l'appelant.
//
// Portable et teste.
package mdview

import (
	"bytes"
	"sort"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// Heading est un titre du document, pour le sommaire.
type Heading struct {
	Level int    `json:"niveau"`
	Text  string `json:"texte"`
	ID    string `json:"id"`
	Line  int    `json:"ligne"`
}

// Result est un document rendu.
type Result struct {
	HTML     string    `json:"html"`
	Headings []Heading `json:"titres"`
	Words    int       `json:"mots"`
	Lines    int       `json:"lignes"`
	// Minutes : duree de lecture estimee (200 mots par minute).
	Minutes int `json:"minutes"`
}

// Options parametre le rendu.
type Options struct {
	// LocalImage rend l'adresse servie d'une image locale (destination
	// relative telle qu'ecrite dans le document), ou "" pour la refuser.
	LocalImage func(dest string) string
}

var md = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(util.Prioritized(codeRenderer{}, 100))),
)

// Render rend un document Markdown.
func Render(src []byte, opt Options) (Result, error) {
	doc := md.Parser().Parse(text.NewReader(src))
	starts := lineStarts(src)
	lineOf := func(off int) int {
		return sort.Search(len(starts), func(i int) bool { return starts[i] > off })
	}

	var res Result
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if n.Type() == ast.TypeBlock && n.Kind() != ast.KindDocument {
			line := 0
			if off, ok := firstOffset(n); ok {
				line = lineOf(off)
			}
			// Bloc de code delimite : la ligne d'ouverture (```), pas celle
			// de son contenu.
			if f, ok := n.(*ast.FencedCodeBlock); ok {
				if f.Info != nil {
					line = lineOf(f.Info.Segment.Start)
				} else if line > 1 {
					line--
				}
			}
			if line > 0 {
				n.SetAttributeString("data-line", []byte(strconv.Itoa(line)))
			}
		}
		switch v := n.(type) {
		case *ast.Heading:
			h := Heading{Level: v.Level, Text: plainText(v, src)}
			if id, ok := v.AttributeString("id"); ok {
				if b, ok := id.([]byte); ok {
					h.ID = string(b)
				}
			}
			if off, ok := firstOffset(v); ok {
				h.Line = lineOf(off)
			}
			res.Headings = append(res.Headings, h)
		case *ast.Image:
			rewriteImage(v, opt)
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return Result{}, err
	}

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return Result{}, err
	}
	res.HTML = buf.String()
	res.Words = len(strings.Fields(string(src)))
	if len(src) > 0 {
		res.Lines = bytes.Count(src, []byte("\n")) + 1
		if src[len(src)-1] == '\n' {
			res.Lines--
		}
	}
	if res.Words > 0 {
		res.Minutes = (res.Words + 199) / 200
	}
	if res.Headings == nil {
		res.Headings = []Heading{}
	}
	return res, nil
}

func lineStarts(src []byte) []int {
	starts := []int{0}
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	return starts
}

// firstOffset rend le debut du premier segment de texte d'un bloc ou de
// ses descendants (une liste ou une citation n'ont pas de texte propre).
func firstOffset(n ast.Node) (int, bool) {
	if n.Type() == ast.TypeBlock && n.Lines().Len() > 0 {
		return n.Lines().At(0).Start, true
	}
	if t, ok := n.(*ast.Text); ok {
		return t.Segment.Start, true
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if off, ok := firstOffset(c); ok {
			return off, true
		}
	}
	return 0, false
}

func plainText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch t := c.(type) {
		case *ast.Text:
			b.Write(t.Segment.Value(src))
			if t.SoftLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		}
		return ast.WalkContinue, nil
	})
	return strings.TrimSpace(b.String())
}

// rewriteImage ne laisse charger que les images locales, par l'adresse de
// l'appelant ; une image distante est remplacee par la page (data-distante).
func rewriteImage(img *ast.Image, opt Options) {
	dest := string(img.Destination)
	lower := strings.ToLower(dest)
	switch {
	case strings.HasPrefix(lower, "data:image/"):
		return
	case strings.HasPrefix(lower, "http:"), strings.HasPrefix(lower, "https:"), strings.HasPrefix(lower, "//"):
		img.Destination = nil
		img.SetAttributeString("data-distante", []byte(dest))
		return
	}
	url := ""
	if opt.LocalImage != nil && !strings.Contains(lower, ":") {
		url = opt.LocalImage(dest)
	}
	if url == "" {
		img.Destination = nil
		img.SetAttributeString("data-introuvable", []byte(dest))
		return
	}
	img.Destination = []byte(url)
}

// codeRenderer ecrit les blocs de code avec leur ligne source : le rendu
// standard de goldmark n'y place aucun attribut.
type codeRenderer struct{}

func (codeRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderCode)
	reg.Register(ast.KindCodeBlock, renderCode)
}

func renderCode(w util.BufWriter, src []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</code></pre>\n")
		return ast.WalkContinue, nil
	}
	_, _ = w.WriteString("<pre")
	if v, ok := n.AttributeString("data-line"); ok {
		if b, ok := v.([]byte); ok {
			_, _ = w.WriteString(` data-line="` + string(b) + `"`)
		}
	}
	_, _ = w.WriteString("><code")
	if f, ok := n.(*ast.FencedCodeBlock); ok {
		if lang := f.Language(src); lang != nil {
			_, _ = w.WriteString(` class="language-`)
			_, _ = w.Write(util.EscapeHTML(lang))
			_ = w.WriteByte('"')
		}
	}
	_ = w.WriteByte('>')
	for i := 0; i < n.Lines().Len(); i++ {
		seg := n.Lines().At(i)
		html.DefaultWriter.RawWrite(w, seg.Value(src))
	}
	return ast.WalkContinue, nil
}
