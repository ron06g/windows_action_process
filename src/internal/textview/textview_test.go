package textview

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		raw  []byte
		enc  Encoding
		bom  bool
	}{
		{"utf-8 avec BOM", []byte("\xEF\xBB\xBFété"), UTF8, true},
		{"utf-16 le", []byte{0xFF, 0xFE, 'a', 0}, UTF16LE, true},
		{"utf-16 be", []byte{0xFE, 0xFF, 0, 'a'}, UTF16BE, true},
		{"utf-8 valide", []byte("été"), UTF8, false},
		{"ascii", []byte("abc"), UTF8, false},
		{"windows-1252", []byte{'c', 0xE9, 't', 0xE9}, Windows1252, false},
	}
	for _, c := range cases {
		enc, bom := Detect(c.raw)
		if enc != c.enc || bom != c.bom {
			t.Errorf("%s : %s/%v, attendu %s/%v", c.name, enc, bom, c.enc, c.bom)
		}
	}
}

func TestDecodeEncodeRoundTrip(t *testing.T) {
	files := map[string][]byte{
		"utf-8 crlf bom": []byte("\xEF\xBB\xBFligne 1 é\r\nligne 2 😀\r\n"),
		"utf-8 lf":       []byte("a\nb\n"),
		"cr seul":        []byte("a\rb"),
		"windows-1252":   {'C', 0xE9, 'l', 0xE8, 'b', 'r', 'e', ' ', 0x80, '\r', '\n'},
		"utf-16 le crlf": {0xFF, 0xFE, 'a', 0, '\r', 0, '\n', 0, 0xE9, 0},
		"utf-16 be":      {0xFE, 0xFF, 0, 'a', 0, '\n', 0, 'b'},
		"sans fin":       []byte("une seule ligne"),
		"vide":           {},
	}
	for name, raw := range files {
		txt, err := Decode(raw, Auto)
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		if strings.Contains(txt.Content, "\r") {
			t.Errorf("%s : CR non normalise", name)
		}
		back, err := Encode(txt.Content, txt.Encoding, txt.BOM, txt.EOL)
		if err != nil {
			t.Fatalf("%s : %v", name, err)
		}
		if !bytes.Equal(back, raw) {
			t.Errorf("%s : aller-retour\n%q\n%q", name, raw, back)
		}
	}
}

func TestDecodeDetails(t *testing.T) {
	txt, _ := Decode([]byte{'C', 0xE9, 'l', 0xE8, 'b', 'r', 'e', ' ', 0x80}, Auto)
	if txt.Encoding != Windows1252 || txt.Content != "Célèbre €" {
		t.Errorf("windows-1252 : %+v", txt)
	}

	// CP437 : les dessins des .nfo.
	txt, _ = Decode([]byte{0xC9, 0xCD, 0xBB, ' ', 0xB0, 0xB1, 0xB2, 0xDB}, CP437)
	if txt.Content != "╔═╗ ░▒▓█" {
		t.Errorf("cp437 : %q", txt.Content)
	}

	txt, _ = Decode([]byte("a\r\nb\nc\r\n"), Auto)
	if txt.EOL != CRLF || !txt.Mixed {
		t.Errorf("fins de ligne mixtes : %+v", txt)
	}
	txt, _ = Decode([]byte("a\nb\nc\r\n"), Auto)
	if txt.EOL != LF || !txt.Mixed {
		t.Errorf("LF dominant : %+v", txt)
	}

	// UTF-8 force sur un fichier qui ne l'est pas : remplacement signale.
	txt, _ = Decode([]byte{'a', 0xE9}, UTF8)
	if !txt.Lossy || txt.Content != "a�" {
		t.Errorf("utf-8 force : %+v", txt)
	}

	txt, _ = Decode([]byte("MZ\x00\x00binaire"), Auto)
	if !txt.Binary {
		t.Error("fichier binaire non signale")
	}

	if _, err := Decode([]byte("x"), "ebcdic"); err == nil {
		t.Error("encodage inconnu accepte")
	}
}

func TestEncodeUnsupported(t *testing.T) {
	_, err := Encode("ok\nprix : 10 €, sourire 😀", Windows1252, false, CRLF)
	var u *UnsupportedError
	if !errors.As(err, &u) || u.Rune != '😀' || u.Line != 2 || u.Col != 22 {
		t.Fatalf("erreur attendue sur l'emoji : %v (%+v)", err, u)
	}
	if !strings.Contains(err.Error(), "Windows-1252") {
		t.Errorf("message : %v", err)
	}
	if _, err := Encode("╔═╗", CP437, false, CRLF); err != nil {
		t.Errorf("cp437 : %v", err)
	}
}

func TestCounts(t *testing.T) {
	for in, want := range map[string][2]int{
		"":                 {0, 0},
		"un":               {1, 1},
		"un deux\ntrois\n": {2, 3},
		"a\n\nb":           {3, 2},
	} {
		l, w := Counts(in)
		if l != want[0] || w != want[1] {
			t.Errorf("Counts(%q) = %d, %d ; attendu %v", in, l, w, want)
		}
	}
}
