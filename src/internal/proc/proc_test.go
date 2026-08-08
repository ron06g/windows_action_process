package proc

import "testing"

func TestNormalizeName(t *testing.T) {
	cases := map[string]string{
		"steam.exe":                        "steam.exe",
		"Steam.EXE":                        "steam.exe",
		`C:\Program Files\Steam\steam.exe`: "steam.exe",
		`"C:/jeux/Steam/steam.exe"`:        "steam.exe",
		"  notepad.exe  ":                  "notepad.exe",
		"":                                 "",
	}
	for in, want := range cases {
		if got := NormalizeName(in); got != want {
			t.Fatalf("NormalizeName(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestMatcherName(t *testing.T) {
	m, err := NewMatcher(`C:\Program Files\Steam\steam.exe`, "")
	if err != nil {
		t.Fatalf("NewMatcher : %v", err)
	}

	if !m.MatchesName("Steam.exe") {
		t.Fatal("la comparaison doit ignorer la casse")
	}
	if !m.MatchesName(`D:\autre\steam.exe`) {
		t.Fatal("la comparaison doit ignorer le chemin")
	}
	if m.MatchesName("steamwebhelper.exe") {
		t.Fatal("faux positif sur un nom different")
	}
	if m.NeedsCmdline() {
		t.Fatal("sans filtre, la ligne de commande ne doit pas etre lue")
	}
}

func TestMatcherNameWithoutExtension(t *testing.T) {
	m, err := NewMatcher("steam", "")
	if err != nil {
		t.Fatalf("NewMatcher : %v", err)
	}
	if !m.MatchesName("steam.exe") {
		t.Fatal("un nom saisi sans extension doit correspondre a l'executable")
	}
	if !m.MatchesName("steam") {
		t.Fatal("le nom exact doit toujours correspondre")
	}
}

func TestMatcherEmptyProcessName(t *testing.T) {
	if _, err := NewMatcher("   ", ""); err == nil {
		t.Fatal("un nom de processus vide doit etre refuse")
	}
}

func TestMatcherCmdlineSubstring(t *testing.T) {
	m, err := NewMatcher("steam.exe", "-BigPicture")
	if err != nil {
		t.Fatalf("NewMatcher : %v", err)
	}
	if !m.NeedsCmdline() {
		t.Fatal("un filtre impose la lecture de la ligne de commande")
	}
	if !m.MatchesCmdline(`"C:\Steam\steam.exe" -bigpicture -silent`) {
		t.Fatal("la recherche doit ignorer la casse")
	}
	if m.MatchesCmdline(`"C:\Steam\steam.exe" -silent`) {
		t.Fatal("faux positif : l'argument est absent")
	}
	if m.MatchesCmdline("") {
		t.Fatal("une ligne de commande illisible ne peut pas satisfaire un filtre")
	}
}

func TestMatcherCmdlineRegex(t *testing.T) {
	m, err := NewMatcher("steam.exe", `re:-(bigpicture|gamepadui)\b`)
	if err != nil {
		t.Fatalf("NewMatcher : %v", err)
	}
	if !m.MatchesCmdline("steam.exe -gamepadui") {
		t.Fatal("l'expression reguliere doit correspondre")
	}
	if m.MatchesCmdline("steam.exe -bigpicturemode") {
		t.Fatal("la limite de mot doit etre respectee")
	}
}

func TestMatcherInvalidRegex(t *testing.T) {
	if _, err := NewMatcher("steam.exe", "re:[invalide"); err == nil {
		t.Fatal("une expression reguliere invalide doit etre signalee")
	}
}

func TestMatcherNames(t *testing.T) {
	m, _ := NewMatcher("steam", "")
	names := m.Names()
	if len(names) != 2 || names[0] != "steam" || names[1] != "steam.exe" {
		t.Fatalf("cles d'indexation inattendues : %v", names)
	}

	m2, _ := NewMatcher("steam.exe", "")
	if names := m2.Names(); len(names) != 1 {
		t.Fatalf("une seule cle attendue, obtenu %v", names)
	}
}
