package mdview

import (
	"strings"
	"testing"
)

const doc = "# ProcWatch\n" + // 1
	"\n" +
	"Utilitaire **léger**.\n" + // 3
	"\n" +
	"## Utilisation\n" + // 5
	"\n" +
	"* un\n" + // 7
	"* deux\n" +
	"\n" +
	"| a | b |\n" + // 10
	"|---|---|\n" +
	"| 1 | 2 |\n" +
	"\n" +
	"```bat\n" + // 14
	"echo <x> & y\n" +
	"```\n" +
	"\n" +
	"- [x] fait\n" + // 18
	"- [ ] à faire\n" +
	"\n" +
	"<script>alert(1)</script>\n" + // 21
	"\n" +
	"<b>gras brut</b> et [lien](javascript:alert(1))\n" + // 23
	"\n" +
	"![local](images/a.png) ![loin](https://exemple.fr/x.png) ![abs](C:/x.png)\n" + // 25
	"\n" +
	"> citation\n" // 27

func render(t *testing.T) Result {
	t.Helper()
	res, err := Render([]byte(doc), Options{LocalImage: func(dest string) string {
		if dest == "images/a.png" {
			return "/local/images/a.png"
		}
		return ""
	}})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestRenderBlocksAndLines(t *testing.T) {
	h := render(t).HTML
	for _, want := range []string{
		`<h1 id="procwatch" data-line="1">ProcWatch</h1>`,
		`<p data-line="3">Utilitaire <strong>léger</strong>.</p>`,
		`<h2 id="utilisation" data-line="5">`,
		`<ul data-line="7">`,
		`<table data-line="10">`,
		`<pre data-line="14"><code class="language-bat">echo &lt;x&gt; &amp; y`,
		`checked="" disabled="" type="checkbox"`,
		`<blockquote data-line="27">`,
		`src="/local/images/a.png"`,
		`data-distante="https://exemple.fr/x.png"`,
		`data-introuvable="C:/x.png"`,
	} {
		if !strings.Contains(h, want) {
			t.Errorf("absent : %s", want)
		}
	}
}

func TestRenderIsSafe(t *testing.T) {
	h := render(t).HTML
	for _, bad := range []string{"<script", "alert(1)</script>", "<b>gras", "javascript:", "https://exemple.fr/x.png\""} {
		if strings.Contains(h, bad) && !strings.Contains(bad, "https") {
			t.Errorf("present : %s", bad)
		}
	}
	// L'image distante n'a aucune adresse chargeable.
	if strings.Contains(h, `src="https:`) {
		t.Error("image distante chargee")
	}
}

func TestHeadingsAndCounts(t *testing.T) {
	res := render(t)
	if len(res.Headings) != 2 {
		t.Fatalf("titres : %+v", res.Headings)
	}
	if h := res.Headings[1]; h.Level != 2 || h.Text != "Utilisation" || h.ID != "utilisation" || h.Line != 5 {
		t.Errorf("titre : %+v", h)
	}
	if res.Lines != 27 || res.Words == 0 || res.Minutes != 1 {
		t.Errorf("comptages : %d lignes, %d mots, %d min", res.Lines, res.Words, res.Minutes)
	}
	empty, _ := Render(nil, Options{})
	if empty.Lines != 0 || empty.Minutes != 0 || empty.Headings == nil {
		t.Errorf("document vide : %+v", empty)
	}
}
