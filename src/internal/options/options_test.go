package options

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"procwatch/internal/config"
)

func TestAutostartFrom(t *testing.T) {
	cases := []struct {
		user, machine bool
		want          Autostart
	}{
		{false, false, AutostartNone},
		{true, false, AutostartUser},
		{false, true, AutostartMachine},
		{true, true, AutostartMachine},
	}
	for _, c := range cases {
		if got := AutostartFrom(c.user, c.machine); got != c.want {
			t.Errorf("AutostartFrom(%v, %v) = %q, attendu %q", c.user, c.machine, got, c.want)
		}
	}
	if Autostart("jamais").Valid() || !AutostartNone.Valid() {
		t.Error("validation du mode de demarrage incorrecte")
	}
}

func TestDescribeAutostart(t *testing.T) {
	const cmd = `"C:\Outils\ProcWatch.exe"`
	cases := []struct {
		name    string
		r       Registered
		mode    Autostart
		etat    string
		reparer bool
		cle     string
	}{
		{"aucune", Registered{}, AutostartNone, "neutre", false, ""},
		{"session", Registered{UserOn: true, UserCommand: cmd}, AutostartUser, "ok", false, `HKCU\…\Run\ProcWatch`},
		{"casse indifferente", Registered{UserOn: true, UserCommand: strings.ToLower(cmd)}, AutostartUser, "ok", false, `HKCU\…\Run\ProcWatch`},
		{"poste", Registered{MachineOn: true, MachineCommand: cmd}, AutostartMachine, "ok", false, `HKLM\…\Run\ProcWatch`},
		{"executable deplace", Registered{UserOn: true, UserCommand: `"D:\ancien\ProcWatch.exe"`}, AutostartUser, "attention", true, `HKCU\…\Run\ProcWatch`},
		{"inscrit deux fois", Registered{UserOn: true, MachineOn: true, UserCommand: cmd, MachineCommand: cmd}, AutostartMachine, "attention", true, ""},
	}
	for _, c := range cases {
		mode, st := DescribeAutostart(c.r, cmd, "ProcWatch")
		if mode != c.mode || st.Etat != c.etat || st.Reparer != c.reparer || st.Cle != c.cle || st.Texte == "" {
			t.Errorf("%s : mode %q, statut %+v", c.name, mode, st)
		}
	}
}

func TestFromConfig(t *testing.T) {
	cfg := config.Default()
	cfg.LogLevel = "warning"
	cfg.DetectionMode = "events"
	cfg.PollIntervalSeconds = 1.5

	v := FromConfig(cfg, AutostartUser)
	want := Values{
		Demarrage:           AutostartUser,
		ClicGauche:          "main_window",
		Notifications:       true,
		Detection:           "events",
		Intervalle:          1.5,
		DelaiInit:           config.DefaultInitDelaySeconds,
		DeclencherSiPresent: false,
		MasquerConsoles:     true,
		DureeMaxScript:      0,
		NiveauJournal:       "warn",
		IdeaList:            false,
		IdeaListFichiers:    []string{},
		IdeaListFermer:      true,
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("FromConfig =\n%+v\nattendu\n%+v", v, want)
	}
}

func TestPatchIdeaList(t *testing.T) {
	var p Patch
	raw := `{"idealist":true,"idealistFermer":false,"idealistFichiers":["D:\\Projets\\IDEES.md","G:\\Mon Drive\\maison.MD"],"clicGauche":"idealist"}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	if err := p.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	il := cfg.IdeaList
	if !il.Enabled || il.CloseOnBlur || len(il.Files) != 2 || cfg.TrayLeftClick != config.TrayIdeaList {
		t.Fatalf("IdeaList non appliquee : %+v, clic %q", il, cfg.TrayLeftClick)
	}

	for _, bad := range []string{
		`{"idealistFichiers":["relatif.md"]}`,
		`{"idealistFichiers":["D:\\notes.txt"]}`,
		`{"idealistFichiers":["D:\\a.md","d:\\A.md"]}`,
	} {
		var q Patch
		if err := json.Unmarshal([]byte(bad), &q); err != nil {
			t.Fatal(err)
		}
		c := config.Default()
		if err := q.Apply(&c); err == nil {
			t.Errorf("%s accepte", bad)
		}
	}
}

// Un patch decode depuis la page ne touche que les champs presents.
func TestPatchAppliesOnlyPresentFields(t *testing.T) {
	var p Patch
	if err := json.Unmarshal([]byte(`{"detection":"events","intervalle":0.5,"clicGauche":"options"}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.TouchesConfig() {
		t.Fatal("le patch modifie la configuration")
	}

	cfg := config.Default()
	cfg.Watchers = []config.Watcher{{ID: "rule-001", Name: "a", ProcessName: "a.exe", Enabled: true}}
	before := cfg.Clone()

	if err := p.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.DetectionMode != config.DetectEvents || cfg.PollIntervalSeconds != 0.5 || cfg.TrayLeftClick != config.TrayOptions {
		t.Fatalf("champs non appliques : %+v", cfg)
	}

	// Tout le reste est intact, regles comprises.
	cfg.DetectionMode, cfg.PollIntervalSeconds, cfg.TrayLeftClick = before.DetectionMode, before.PollIntervalSeconds, before.TrayLeftClick
	if !reflect.DeepEqual(cfg, before) {
		t.Fatalf("champs hors patch modifies :\n%+v\n%+v", cfg, before)
	}
}

func TestPatchAutostartOnlyDoesNotTouchConfig(t *testing.T) {
	var p Patch
	if err := json.Unmarshal([]byte(`{"demarrage":"machine"}`), &p); err != nil {
		t.Fatal(err)
	}
	if p.TouchesConfig() {
		t.Fatal("le demarrage automatique ne fait pas partie de la configuration")
	}
	if err := p.ValidateAutostart(); err != nil {
		t.Fatal(err)
	}
	bad := Autostart("toujours")
	if err := (Patch{Demarrage: &bad}).ValidateAutostart(); err == nil {
		t.Fatal("mode inconnu accepte")
	}
}

// Une seule valeur invalide et rien n'est modifie.
func TestPatchRejectsInvalidValuesAtomically(t *testing.T) {
	invalid := []string{
		`{"intervalle":0.2}`,
		`{"intervalle":4000}`,
		`{"delaiInit":-1}`,
		`{"delaiInit":3601}`,
		`{"dureeMaxScript":-5}`,
		`{"dureeMaxScript":90000}`,
		`{"niveauJournal":"bavard"}`,
		`{"detection":"magie"}`,
		`{"clicGauche":"double"}`,
		`{"notifications":false,"intervalle":0}`,
	}
	for _, raw := range invalid {
		var p Patch
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		cfg := config.Default()
		before := config.Default()
		err := p.Apply(&cfg)
		if err == nil {
			t.Errorf("%s accepte", raw)
			continue
		}
		if !reflect.DeepEqual(cfg, before) {
			t.Errorf("%s : configuration modifiee malgre l'erreur", raw)
		}
	}
}

func TestPatchErrorMessagesUseFrenchNumbers(t *testing.T) {
	v := 0.1
	err := Patch{Intervalle: &v}.Apply(new(config.Config))
	if err == nil || !strings.Contains(err.Error(), "0,5") {
		t.Fatalf("message inattendu : %v", err)
	}
}
