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
	m, err := NewMatcher(Criteria{ProcessName: `C:\Program Files\Steam\steam.exe`})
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
	if m.NeedsCmdline() || m.NeedsWindowTitle() {
		t.Fatal("sans filtre, aucune lecture couteuse ne doit etre demandee")
	}
}

func TestMatcherNameWithoutExtension(t *testing.T) {
	m, err := NewMatcher(Criteria{ProcessName: "steam"})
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
	if _, err := NewMatcher(Criteria{ProcessName: "   "}); err == nil {
		t.Fatal("un nom de processus vide doit etre refuse")
	}
}

func TestMatcherCmdlineSubstring(t *testing.T) {
	m, err := NewMatcher(Criteria{ProcessName: "steam.exe", CmdFilter: "-BigPicture"})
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
	m, err := NewMatcher(Criteria{ProcessName: "steam.exe", CmdFilter: `re:-(bigpicture|gamepadui)\b`})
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
	if _, err := NewMatcher(Criteria{ProcessName: "steam.exe", CmdFilter: "re:[invalide"}); err == nil {
		t.Fatal("une expression reguliere invalide doit etre signalee")
	}
	if _, err := NewMatcher(Criteria{ProcessName: "steam.exe", WindowTitle: "re:(non-fermee"}); err == nil {
		t.Fatal("un titre de fenetre invalide doit etre signale")
	}
}

func TestMatcherWindowTitle(t *testing.T) {
	m, err := NewMatcher(Criteria{ProcessName: "notepad.exe", WindowTitle: "rapport"})
	if err != nil {
		t.Fatalf("NewMatcher : %v", err)
	}
	if !m.NeedsWindowTitle() {
		t.Fatal("un titre impose l'enumeration des fenetres")
	}
	if m.NeedsCmdline() {
		t.Fatal("un titre ne doit pas declencher la lecture des lignes de commande")
	}

	if !m.MatchesTitles([]string{"Sans titre - Bloc-notes", "Rapport 2026.txt - Bloc-notes"}) {
		t.Fatal("une seule fenetre correspondante doit suffire")
	}
	if m.MatchesTitles([]string{"Sans titre - Bloc-notes"}) {
		t.Fatal("faux positif : aucun titre ne correspond")
	}
	if m.MatchesTitles(nil) {
		t.Fatal("un processus sans fenetre ne peut pas satisfaire un critere de titre")
	}
}

func TestMatcherWindowTitleRegex(t *testing.T) {
	m, err := NewMatcher(Criteria{ProcessName: "chrome.exe", WindowTitle: `re:^Facture \d+`})
	if err != nil {
		t.Fatalf("NewMatcher : %v", err)
	}
	if !m.MatchesTitles([]string{"Facture 2026 - Google Chrome"}) {
		t.Fatal("l'expression reguliere doit correspondre")
	}
	if m.MatchesTitles([]string{"Devis 2026 - Google Chrome"}) {
		t.Fatal("faux positif")
	}
}

func TestMatcherWithoutTitleAcceptsEverything(t *testing.T) {
	m, _ := NewMatcher(Criteria{ProcessName: "steam.exe"})
	if !m.MatchesTitles(nil) {
		t.Fatal("sans critere de titre, l'absence de fenetre ne doit pas bloquer")
	}
}

func TestMatcherNames(t *testing.T) {
	m, _ := NewMatcher(Criteria{ProcessName: "steam"})
	names := m.Names()
	if len(names) != 2 || names[0] != "steam" || names[1] != "steam.exe" {
		t.Fatalf("cles d'indexation inattendues : %v", names)
	}

	m2, _ := NewMatcher(Criteria{ProcessName: "steam.exe"})
	if names := m2.Names(); len(names) != 1 {
		t.Fatalf("une seule cle attendue, obtenu %v", names)
	}
}

func TestTitlesByPID(t *testing.T) {
	grouped := TitlesByPID([]Window{
		{PID: 10, Title: "A"},
		{PID: 10, Title: "B"},
		{PID: 20, Title: "C"},
		{PID: 30, Title: "   "},
	})

	if len(grouped[10]) != 2 || grouped[10][0] != "A" {
		t.Fatalf("regroupement incorrect : %v", grouped[10])
	}
	if len(grouped[20]) != 1 {
		t.Fatalf("regroupement incorrect : %v", grouped[20])
	}
	if _, ok := grouped[30]; ok {
		t.Fatal("un titre vide ne doit pas etre conserve")
	}
}
