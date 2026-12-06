package webui

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestParseRequest(t *testing.T) {
	r, err := ParseRequest(`{"id":7,"method":"diag.ping","data":{"n":1}}`)
	if err != nil {
		t.Fatalf("requete valide refusee : %v", err)
	}
	if r.ID != 7 || r.Method != "diag.ping" || string(r.Data) != `{"n":1}` {
		t.Fatalf("requete mal decodee : %+v", r)
	}

	for _, raw := range []string{
		`pas du json`,
		`{"method":"x"}`,
		`{"id":0,"method":"x"}`,
		`{"id":3,"method":"  "}`,
		`"texte"`,
	} {
		if _, err := ParseRequest(raw); err == nil {
			t.Errorf("message invalide accepte : %s", raw)
		}
	}
}

func TestEncodeResponse(t *testing.T) {
	ok, err := EncodeResponse(4, map[string]int{"n": 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(ok), &got); err != nil {
		t.Fatal(err)
	}
	if got["id"] != float64(4) || got["ok"] != true || got["error"] != nil {
		t.Fatalf("reponse de succes inattendue : %s", ok)
	}

	ko, err := EncodeResponse(5, "ignore", errors.New("refuse"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ko, `"ok":false`) || !strings.Contains(ko, `"error":"refuse"`) || strings.Contains(ko, "ignore") {
		t.Fatalf("reponse d'erreur inattendue : %s", ko)
	}

	// Une valeur non serialisable produit tout de meme une reponse, pour que
	// la page ne reste pas en attente.
	bad, err := EncodeResponse(6, make(chan int), nil)
	if err == nil || !strings.Contains(bad, `"id":6`) || !strings.Contains(bad, `"ok":false`) {
		t.Fatalf("donnee non serialisable mal traitee : %s, %v", bad, err)
	}
}

func TestEncodeEvent(t *testing.T) {
	s, err := EncodeEvent("diag.ouverture", map[string]int{"ms": 120})
	if err != nil {
		t.Fatal(err)
	}
	if s != `{"event":"diag.ouverture","data":{"ms":120}}` {
		t.Fatalf("evenement inattendu : %s", s)
	}
}

func TestAssetPath(t *testing.T) {
	valid := map[string]string{
		"http://procwatch.localhost/diagnostic.html":        "diagnostic.html",
		"http://PROCWATCH.localhost/commun.css":             "commun.css",
		"http://procwatch.localhost/pages/options.html?x=1": "pages/options.html",
		"http://procwatch.localhost/bridge.js#fin":          "bridge.js",
	}
	for uri, want := range valid {
		got, ok := AssetPath(uri)
		if !ok || got != want {
			t.Errorf("AssetPath(%q) = %q, %v ; attendu %q", uri, got, ok, want)
		}
	}

	refused := []string{
		"http://procwatch.localhost/",
		"http://procwatch.localhost/../secret.txt",
		"http://procwatch.localhost/%2e%2e/secret.txt",
		"http://procwatch.localhost/pages/../../secret.txt",
		"http://procwatch.localhost/a//b.css",
		`http://procwatch.localhost/a\b.css`,
		"https://procwatch.localhost/diagnostic.html",
		"http://procwatch.localhost.example.com/diagnostic.html",
		"http://example.com/diagnostic.html",
		"file:///C:/Windows/win.ini",
	}
	for _, uri := range refused {
		if got, ok := AssetPath(uri); ok {
			t.Errorf("AssetPath(%q) accepte : %q", uri, got)
		}
	}
}

func TestURLClassification(t *testing.T) {
	cases := []struct {
		uri      string
		internal bool
		external bool
	}{
		{"http://procwatch.localhost/diagnostic.html", true, false},
		{"about:blank", true, false},
		{"https://example.com/page", false, true},
		{"http://example.com", false, true},
		{"file:///C:/Windows/win.ini", false, false},
		{"javascript:alert(1)", false, false},
		{"mailto:a@b.c", false, false},
		{"https://procwatch.localhost/x", false, true},
	}
	for _, c := range cases {
		if got := IsInternalURL(c.uri); got != c.internal {
			t.Errorf("IsInternalURL(%q) = %v", c.uri, got)
		}
		if got := IsExternalWebURL(c.uri); got != c.external {
			t.Errorf("IsExternalWebURL(%q) = %v", c.uri, got)
		}
	}
}

func TestResponseHeaders(t *testing.T) {
	h := ResponseHeaders("page.html")
	for _, want := range []string{
		"Content-Type: text/html; charset=utf-8",
		"Content-Security-Policy: default-src 'none';",
		"connect-src 'none'",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("en-tete manquant %q dans %q", want, h)
		}
	}
	if strings.Contains(h, "\n\n") || strings.HasSuffix(h, "\r\n") {
		t.Errorf("en-tetes mal separes : %q", h)
	}
	if ContentType("x.unknown") != "application/octet-stream" {
		t.Error("type par defaut inattendu")
	}
}
