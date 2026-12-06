package hotkeys

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"procwatch/internal/config"
)

func TestParseComboAndString(t *testing.T) {
	cases := []struct {
		in, canon string
		combo     Combo
	}{
		{"Ctrl+Alt+Win+0", "Ctrl+Alt+Win+0", Combo{ModCtrl | ModAlt | ModWin, '0'}},
		// Ordre libre, casse indifferente, alias francais.
		{"win + maj + i", "Shift+Win+I", Combo{ModShift | ModWin, 'I'}},
		{"Control+alt+t", "Ctrl+Alt+T", Combo{ModCtrl | ModAlt, 'T'}},
		{"F9", "F9", Combo{0, 0x78}},
		{"Ctrl+f24", "Ctrl+F24", Combo{ModCtrl, 0x87}},
		{"Alt+Num7", "Alt+Num7", Combo{ModAlt, 0x67}},
		{"Ctrl+OemPlus", "Ctrl+OemPlus", Combo{ModCtrl, 0xBB}},
		{"Ctrl+Alt+oem4", "Ctrl+Alt+Oem4", Combo{ModCtrl | ModAlt, 0xDB}},
		{"Ctrl+VK_E8", "Ctrl+VK_E8", Combo{ModCtrl, 0xE8}},
		{"MediaPlayPause", "MediaPlayPause", Combo{0, 0xB3}},
		{"Ctrl+Space", "Ctrl+Space", Combo{ModCtrl, 0x20}},
	}
	for _, c := range cases {
		got, err := ParseCombo(c.in)
		if err != nil {
			t.Errorf("ParseCombo(%q) : %v", c.in, err)
			continue
		}
		if got != c.combo {
			t.Errorf("ParseCombo(%q) = %+v, attendu %+v", c.in, got, c.combo)
		}
		if got.String() != c.canon {
			t.Errorf("String(%q) = %q, attendu %q", c.in, got.String(), c.canon)
		}
		// Aller-retour : la forme canonique se relit a l'identique.
		if again, err := ParseCombo(got.String()); err != nil || again != got {
			t.Errorf("aller-retour de %q : %+v, %v", c.in, again, err)
		}
	}

	for _, bad := range []string{"", "Ctrl+", "Ctrl+Hyper+A", "Ctrl+Truc", "Ctrl+F25", "Ctrl+VK_00", "+"} {
		if _, err := ParseCombo(bad); err == nil {
			t.Errorf("ParseCombo(%q) accepte", bad)
		}
	}
}

func TestComboCheck(t *testing.T) {
	ok := []string{"Ctrl+Alt+T", "Win+Shift+I", "F9", "Shift+F5", "Pause", "MediaNext", "Ctrl+F12", "Alt+Space"}
	for _, s := range ok {
		c, _ := ParseCombo(s)
		if err := c.Check(); err != nil {
			t.Errorf("%s refusee : %v", s, err)
		}
	}
	bad := map[string]error{
		"A":          ErrNeedModifier,
		"Shift+A":    ErrNeedModifier,
		"Enter":      ErrNeedModifier,
		"F12":        ErrF12Reserved,
		"Ctrl+VK_11": ErrModifierOnly, // VK_CONTROL
		"Alt+VK_5B":  ErrModifierOnly, // VK_LWIN
	}
	for s, want := range bad {
		c, err := ParseCombo(s)
		if err != nil {
			t.Fatalf("ParseCombo(%q) : %v", s, err)
		}
		if err := c.Check(); !errors.Is(err, want) {
			t.Errorf("%s : %v, attendu %v", s, err, want)
		}
	}
}

func TestShellReserved(t *testing.T) {
	for s, want := range map[string]bool{
		"Ctrl+Alt+Win+0": true,
		"Win+1":          true,
		"Shift+Win+9":    true,
		"Ctrl+Alt+0":     false, // sans Win
		"Ctrl+Alt+Win+M": false,
		"Win+Num0":       false, // pave numerique
	} {
		c, err := ParseCombo(s)
		if err != nil {
			t.Fatal(err)
		}
		if c.ShellReserved() != want {
			t.Errorf("%s : ShellReserved = %v", s, !want)
		}
	}
}

func TestDisplayLabel(t *testing.T) {
	c, _ := ParseCombo("Ctrl+Alt+Shift+Win+Oem4")
	if got := DisplayLabel(c, nil); got != "Ctrl+Win+Alt+Maj+Oem4" {
		t.Errorf("sans clavier : %q", got)
	}
	charOf := func(vk uint16) rune {
		if vk == 0xDB {
			return ')'
		}
		return 0
	}
	if got := DisplayLabel(c, charOf); got != "Ctrl+Win+Alt+Maj+)" {
		t.Errorf("AZERTY : %q", got)
	}
	c, _ = ParseCombo("Ctrl+Delete")
	if got := DisplayLabel(c, charOf); got != "Ctrl+Suppr" {
		t.Errorf("touche nommee : %q", got)
	}
	c, _ = ParseCombo("Alt+Num7")
	if got := DisplayLabel(c, charOf); got != "Alt+Pavé 7" {
		t.Errorf("pave numerique : %q", got)
	}
}

func hk(id, keys string, kind config.HotkeyKind) config.Hotkey {
	h := config.Hotkey{ID: id, Keys: keys, Kind: kind, Enabled: true}
	switch kind {
	case config.HotkeyRun:
		h.Command = "notepad.exe"
	case config.HotkeyType:
		h.Text = "bonjour"
	case config.HotkeyAction:
		h.Action = config.ActionIdeaList
	}
	return h
}

func TestValidate(t *testing.T) {
	items := []config.Hotkey{
		hk("hk-001", "win+ctrl+alt+0", config.HotkeyType),
		hk("hk-002", "Ctrl+Alt+T", config.HotkeyRun),
		hk("hk-003", "Shift+Win+I", config.HotkeyAction),
	}
	// Une combinaison deja prise par un raccourci desactive reste permise.
	off := hk("hk-004", "Ctrl+Alt+T", config.HotkeyRun)
	off.Enabled = false
	items = append(items, off)

	out, err := Validate(items)
	if err != nil {
		t.Fatal(err)
	}
	if out[0].Keys != "Ctrl+Alt+Win+0" {
		t.Errorf("combinaison non canonique : %q", out[0].Keys)
	}

	bad := []struct {
		name string
		edit func(*config.Hotkey)
		want string
	}{
		{"combinaison illisible", func(h *config.Hotkey) { h.Keys = "Ctrl+Truc" }, "touche inconnue"},
		{"sans modificateur", func(h *config.Hotkey) { h.Keys = "T" }, "Ctrl, Alt ou Win"},
		{"commande vide", func(h *config.Hotkey) { h.Command = "  " }, "commande"},
		{"type inconnu", func(h *config.Hotkey) { h.Kind = "magie" }, "type d'action"},
		{"doublon actif", func(h *config.Hotkey) { h.Keys = "Ctrl+Alt+Win+0" }, "deux raccourcis actifs"},
	}
	for _, b := range bad {
		list := append([]config.Hotkey(nil), items...)
		b.edit(&list[1])
		if _, err := Validate(list); err == nil || !strings.Contains(err.Error(), b.want) {
			t.Errorf("%s : %v", b.name, err)
		}
	}

	text := hk("hk-010", "Ctrl+Alt+M", config.HotkeyType)
	text.Text = ""
	if _, err := Validate([]config.Hotkey{text}); err == nil {
		t.Error("texte vide accepte")
	}
	act := hk("hk-011", "Ctrl+Alt+M", config.HotkeyAction)
	act.Action = "eteindre"
	if _, err := Validate([]config.Hotkey{act}); err == nil {
		t.Error("action inconnue acceptee")
	}
}

func TestExpand(t *testing.T) {
	now := time.Date(2026, 12, 6, 9, 5, 0, 0, time.Local)
	calls := 0
	clip := func() (string, error) { calls++; return "{date} copié", nil }

	got, err := Expand("Compte rendu du {date} à {heure}", now, clip)
	if err != nil || got != "Compte rendu du 06/12/2026 à 09:05" {
		t.Fatalf("Expand = %q, %v", got, err)
	}
	if calls != 0 {
		t.Error("presse-papier lu sans raison")
	}

	// Le contenu du presse-papier n'est pas redeveloppe ; les accolades
	// inconnues restent telles quelles.
	got, err = Expand("[{presse-papier}] {nom}", now, clip)
	if err != nil || got != "[{date} copié] {nom}" || calls != 1 {
		t.Fatalf("Expand = %q, %v (%d lectures)", got, err, calls)
	}

	failing := func() (string, error) { return "", errors.New("occupé") }
	if _, err := Expand("{presse-papier}", now, failing); err == nil {
		t.Error("echec du presse-papier ignore")
	}
	if got, _ := Expand("sans variable", now, failing); got != "sans variable" {
		t.Errorf("texte simple modifie : %q", got)
	}
}

func TestCRLF(t *testing.T) {
	for in, want := range map[string]string{
		"a\nb":       "a\r\nb",
		"a\r\nb\rc":  "a\r\nb\r\nc",
		"sans ligne": "sans ligne",
		"\n\n":       "\r\n\r\n",
	} {
		if got := CRLF(in); got != want {
			t.Errorf("CRLF(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestStrokes(t *testing.T) {
	got := Strokes("a\r\nb\nc\rd\t😀\x07é")
	want := []Stroke{
		{Unit: 'a'}, {VK: VKReturn},
		{Unit: 'b'}, {VK: VKReturn},
		{Unit: 'c'}, {VK: VKReturn},
		{Unit: 'd'}, {VK: VKTab},
		{Unit: 0xD83D}, {Unit: 0xDE00},
		{Unit: 'é'},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Strokes =\n%+v\nattendu\n%+v", got, want)
	}
}
