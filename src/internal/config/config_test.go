package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWatcherEnabledDefaultsToTrue(t *testing.T) {
	var w Watcher
	if err := json.Unmarshal([]byte(`{"id":"r1","process_name":"steam.exe"}`), &w); err != nil {
		t.Fatalf("unmarshal : %v", err)
	}
	if !w.Enabled {
		t.Fatal("une regle sans cle \"enabled\" doit etre active")
	}

	if err := json.Unmarshal([]byte(`{"id":"r1","enabled":false}`), &w); err != nil {
		t.Fatalf("unmarshal : %v", err)
	}
	if w.Enabled {
		t.Fatal("enabled=false doit etre respecte")
	}
}

func TestUnmarshalKeepsDefaultsForAbsentKeys(t *testing.T) {
	cfg := Default()
	raw := `{"poll_interval_seconds":5,"watchers":[]}`
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("unmarshal : %v", err)
	}

	if cfg.PollIntervalSeconds != 5 {
		t.Fatalf("intervalle = %g, attendu 5", cfg.PollIntervalSeconds)
	}
	if !cfg.NotificationsEnabled {
		t.Fatal("notifications_enabled absent doit conserver la valeur par defaut (true)")
	}
	if cfg.InitDelaySeconds != DefaultInitDelaySeconds {
		t.Fatalf("delai d'init = %d, attendu %d", cfg.InitDelaySeconds, DefaultInitDelaySeconds)
	}
	// Journal desactive par defaut ; un fichier qui le precise garde son choix.
	if cfg.LogLevel != "off" {
		t.Fatalf("niveau de journal par defaut = %q, attendu off", cfg.LogLevel)
	}
	explicit := Default()
	if err := json.Unmarshal([]byte(`{"log_level":"info"}`), &explicit); err != nil || explicit.LogLevel != "info" {
		t.Fatalf("niveau explicite perdu : %q, %v", explicit.LogLevel, err)
	}
}

func TestNormalizeClampsAndRepairs(t *testing.T) {
	cfg := Config{
		PollIntervalSeconds: 0,
		InitDelaySeconds:    -3,
		LogLevel:            "verbeux",
		Watchers: []Watcher{
			{ID: "", Name: "", ProcessName: "steam.exe", Enabled: true},
			{ID: "rule-001", Name: "Doublon", ProcessName: "notepad.exe", Enabled: true},
			{ID: "rule-001", Name: "Doublon 2", ProcessName: "notepad.exe", Enabled: true},
		},
	}

	fixes := cfg.Normalize()
	if len(fixes) == 0 {
		t.Fatal("des corrections etaient attendues")
	}
	if cfg.PollIntervalSeconds != DefaultPollIntervalSeconds {
		t.Fatalf("intervalle non corrige : %g", cfg.PollIntervalSeconds)
	}
	if cfg.InitDelaySeconds != DefaultInitDelaySeconds {
		t.Fatalf("delai d'init non corrige : %d", cfg.InitDelaySeconds)
	}
	if cfg.LogLevel != DefaultLogLevel {
		t.Fatalf("niveau de journal non corrige : %s", cfg.LogLevel)
	}
	if cfg.Watchers[0].Name != "steam.exe" {
		t.Fatalf("nom par defaut incorrect : %q", cfg.Watchers[0].Name)
	}

	seen := map[string]bool{}
	for _, w := range cfg.Watchers {
		if w.ID == "" {
			t.Fatal("identifiant vide apres normalisation")
		}
		if seen[w.ID] {
			t.Fatalf("identifiant duplique apres normalisation : %s", w.ID)
		}
		seen[w.ID] = true
	}
}

func TestNormalizeInitCondition(t *testing.T) {
	cfg := Config{
		Watchers: []Watcher{
			{ID: "rule-001", Name: "Vide", ProcessName: "a.exe", Enabled: true},
			{ID: "rule-002", Name: "Casse", ProcessName: "b.exe", InitCondition: " Running ", Enabled: true},
			{ID: "rule-003", Name: "Inconnue", ProcessName: "c.exe", InitCondition: "parfois", Enabled: true},
		},
	}

	cfg.Normalize()

	// La cle absente reste absente du fichier et vaut "absent" a l'usage.
	if got := cfg.Watchers[0].InitCondition; got != "" {
		t.Fatalf("condition vide modifiee : %q", got)
	}
	if got := cfg.Watchers[0].InitCondition.Normalized(); got != InitIfAbsent {
		t.Fatalf("condition par defaut = %q, attendu %q", got, InitIfAbsent)
	}
	if got := cfg.Watchers[1].InitCondition; got != InitIfRunning {
		t.Fatalf("condition non normalisee : %q", got)
	}
	if got := cfg.Watchers[2].InitCondition; got != InitIfAbsent {
		t.Fatalf("condition inconnue non corrigee : %q", got)
	}
}

func TestPollIntervalAcceptsFractionalSeconds(t *testing.T) {
	cfg := Default()
	if err := json.Unmarshal([]byte(`{"poll_interval_seconds":0.5}`), &cfg); err != nil {
		t.Fatalf("unmarshal : %v", err)
	}
	if fixes := cfg.Normalize(); len(fixes) != 0 {
		t.Fatalf("0.5 s est dans les bornes, corrections inattendues : %v", fixes)
	}
	if got := cfg.PollInterval(); got != 500*time.Millisecond {
		t.Fatalf("PollInterval = %s, attendu 500ms", got)
	}

	// Sous la borne basse, la valeur par defaut reprend la main.
	cfg.PollIntervalSeconds = 0.1
	if fixes := cfg.Normalize(); len(fixes) == 0 {
		t.Fatal("0.1 s doit etre corrige")
	}
	if cfg.PollIntervalSeconds != DefaultPollIntervalSeconds {
		t.Fatalf("intervalle non corrige : %g", cfg.PollIntervalSeconds)
	}
}

func TestNormalizeDetectionMode(t *testing.T) {
	cfg := Default()

	// La cle absente reste absente du fichier et vaut "polling" a l'usage.
	if cfg.Normalize(); cfg.DetectionMode != "" {
		t.Fatalf("mode vide modifie : %q", cfg.DetectionMode)
	}
	if got := cfg.DetectionMode.Normalized(); got != DetectPolling {
		t.Fatalf("mode par defaut = %q, attendu %q", got, DetectPolling)
	}

	cfg.DetectionMode = " Events "
	cfg.Normalize()
	if cfg.DetectionMode != DetectEvents {
		t.Fatalf("mode non normalise : %q", cfg.DetectionMode)
	}

	cfg.DetectionMode = "magie"
	if fixes := cfg.Normalize(); len(fixes) == 0 {
		t.Fatal("un mode inconnu doit etre signale")
	}
	if cfg.DetectionMode != "" {
		t.Fatalf("mode inconnu non corrige : %q", cfg.DetectionMode)
	}
}

func TestNormalizeTrayLeftClick(t *testing.T) {
	cfg := Default()

	// La cle absente reste absente du fichier et vaut la fenetre principale.
	if cfg.Normalize(); cfg.TrayLeftClick != "" {
		t.Fatalf("action vide modifiee : %q", cfg.TrayLeftClick)
	}
	if got := cfg.TrayLeftClick.Normalized(); got != TrayMainWindow {
		t.Fatalf("action par defaut = %q, attendu %q", got, TrayMainWindow)
	}

	cfg.TrayLeftClick = " Options "
	cfg.Normalize()
	if cfg.TrayLeftClick != TrayOptions {
		t.Fatalf("action non normalisee : %q", cfg.TrayLeftClick)
	}

	cfg.TrayLeftClick = "double"
	if fixes := cfg.Normalize(); len(fixes) == 0 {
		t.Fatal("une action inconnue doit etre signalee")
	}
	if cfg.TrayLeftClick != "" || cfg.TrayLeftClick.Normalized() != TrayMainWindow {
		t.Fatalf("action inconnue non corrigee : %q", cfg.TrayLeftClick)
	}
}

func TestIdeaListDefaultsAndNormalize(t *testing.T) {
	// Cle absente : desactivee, aucun fichier, fermeture a la perte du focus.
	cfg := Default()
	if err := json.Unmarshal([]byte(`{"log_level":"info"}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.IdeaList.Enabled || len(cfg.IdeaList.Files) != 0 || !cfg.IdeaList.CloseOnBlur || !cfg.IdeaList.NotifyExternal {
		t.Fatalf("valeurs par defaut : %+v", cfg.IdeaList)
	}
	// Bulles de demarrage et de fermeture : actives si la cle est absente
	// (fichier ecrit par une version anterieure).
	if !cfg.NotifyLifecycle {
		t.Fatal("notify_lifecycle absent doit valoir true")
	}

	// Cle partielle : les autres champs gardent leur valeur par defaut.
	cfg = Default()
	if err := json.Unmarshal([]byte(`{"idealist":{"enabled":true,"files":null}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg.Normalize()
	if !cfg.IdeaList.Enabled || cfg.IdeaList.Files == nil || !cfg.IdeaList.CloseOnBlur {
		t.Fatalf("cle partielle : %+v", cfg.IdeaList)
	}

	cfg.IdeaList.Files = []string{` D:\a.md `, "", `d:\A.md`, `G:\Mon Drive\b.md`}
	if fixes := cfg.Normalize(); len(fixes) == 0 {
		t.Fatal("doublons non signales")
	}
	if want := []string{`D:\a.md`, `G:\Mon Drive\b.md`}; !reflect.DeepEqual(cfg.IdeaList.Files, want) {
		t.Fatalf("fichiers : %q", cfg.IdeaList.Files)
	}

	clone := cfg.Clone()
	clone.IdeaList.Files[0] = "modifie"
	if cfg.IdeaList.Files[0] == "modifie" {
		t.Fatal("Clone partage la liste des fichiers")
	}
}

func TestViewersDefaultsAndNormalize(t *testing.T) {
	// Cle absente : reglages livres.
	cfg := Default()
	if err := json.Unmarshal([]byte(`{"log_level":"info"}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if v := cfg.Viewers; !v.LineNumbers || v.WordWrap || v.Font != "Cascadia Mono" || v.FontSize != 13 ||
		!v.ReloadOnChange || v.Markdown.OpenMode != "read" || v.JSON.SidePanel != "tree" || v.Text.NfoEncoding != "cp437" || !v.Text.NfoDark {
		t.Fatalf("valeurs par defaut : %+v", v)
	}

	// Cle partielle : le reste garde sa valeur par defaut ; valeurs
	// inconnues ramenees.
	cfg = Default()
	raw := `{"viewers":{"word_wrap":true,"font_size":99,"markdown":{"open_mode":"SPLIT"},"json":{"indent":3,"side_panel":"radar"},"text":{"txt_encoding":"ebcdic"}}}`
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	fixes := cfg.Normalize()
	v := cfg.Viewers
	if !v.WordWrap || v.FontSize != 13 || v.Markdown.OpenMode != "split" || !v.Markdown.SyncScroll ||
		v.JSON.Indent != 2 || v.JSON.SidePanel != "tree" || v.JSON.OpenMode != "pretty" || v.Text.TxtEncoding != "auto" {
		t.Fatalf("normalisation : %+v", v)
	}
	if len(fixes) != 4 {
		t.Errorf("corrections : %q", fixes)
	}
	// Indentation par tabulation (0) admise.
	cfg.Viewers.JSON.Indent = 0
	if fixes := cfg.Normalize(); len(fixes) != 0 || cfg.Viewers.JSON.Indent != 0 {
		t.Errorf("tabulation : %q", fixes)
	}
}

func TestHotkeysDefaultsAndNormalize(t *testing.T) {
	// Cle absente : actifs, aucun raccourci.
	cfg := Default()
	if err := json.Unmarshal([]byte(`{"log_level":"info"}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if !cfg.Hotkeys.Enabled || cfg.Hotkeys.Items == nil || len(cfg.Hotkeys.Items) != 0 {
		t.Fatalf("valeurs par defaut : %+v", cfg.Hotkeys)
	}

	raw := `{"hotkeys":{"items":[
		{"id":"hk-001","keys":" Ctrl+Alt+T ","kind":"RUN","command":" wt.exe "},
		{"id":"hk-001","keys":"Win+Shift+I","kind":"action","action":"IdeaList","enabled":true},
		{"keys":"Ctrl+Alt+M","kind":"type","text":"  deux espaces ","method":"collage"},
		{"id":"hk-009","keys":"Ctrl+Alt+X","kind":"teleporter"},
		{"id":"hk-010","keys":"Ctrl+Alt+Y","kind":"action","action":"eteindre"},
		{"id":"hk-011","kind":"run","command":"calc.exe"}
	]}}`
	cfg = Default()
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	fixes := cfg.Normalize()
	items := cfg.Hotkeys.Items
	if !cfg.Hotkeys.Enabled {
		t.Error("cle enabled absente : les raccourcis doivent rester actifs")
	}
	if len(items) != 6 {
		t.Fatalf("aucun raccourci ne doit etre supprime : %d", len(items))
	}
	// Champ "enabled" absent : actif ; espaces retires sauf dans le texte.
	if h := items[0]; !h.Enabled || h.Keys != "Ctrl+Alt+T" || h.Kind != HotkeyRun || h.Command != "wt.exe" {
		t.Errorf("raccourci 1 : %+v", h)
	}
	// Identifiant en double, identifiant absent : remplaces.
	if items[1].ID == "hk-001" || items[2].ID == "" || items[1].ID == items[2].ID {
		t.Errorf("identifiants : %q, %q", items[1].ID, items[2].ID)
	}
	if items[1].Action != ActionIdeaList {
		t.Errorf("action non normalisee : %q", items[1].Action)
	}
	if h := items[2]; h.Text != "  deux espaces " || h.Method != "" {
		t.Errorf("raccourci 3 : %+v", h)
	}
	// Type inconnu, action inconnue, combinaison absente : desactives.
	for _, i := range []int{3, 4, 5} {
		if items[i].Enabled {
			t.Errorf("raccourci %d incoherent laisse actif : %+v", i+1, items[i])
		}
	}
	if len(fixes) < 5 {
		t.Errorf("corrections non signalees : %q", fixes)
	}

	clone := cfg.Clone()
	clone.Hotkeys.Items[0].Command = "modifie"
	if cfg.Hotkeys.Items[0].Command == "modifie" {
		t.Fatal("Clone partage la liste des raccourcis")
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		watcher Watcher
		wantErr error
	}{
		{"sans nom", Watcher{ProcessName: "a.exe", StartScript: "x.bat"}, ErrNameRequired},
		{"sans processus", Watcher{Name: "A", StartScript: "x.bat"}, ErrProcessRequired},
		{"sans action", Watcher{Name: "A", ProcessName: "a.exe"}, ErrNoAction},
		{"init seul", Watcher{Name: "A", ProcessName: "a.exe", InitScript: "i.bat"}, nil},
		{"complet", Watcher{Name: "A", ProcessName: "a.exe", StopScript: "s.bat"}, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.watcher.Validate(); err != tc.wantErr {
				t.Fatalf("erreur = %v, attendu %v", err, tc.wantErr)
			}
		})
	}
}

func TestProcessBaseName(t *testing.T) {
	cases := map[string]string{
		`steam.exe`:                        "steam.exe",
		`C:\Program Files\Steam\steam.exe`: "steam.exe",
		`"C:/jeux/app.exe"`:                "app.exe",
		``:                                 "",
	}
	for in, want := range cases {
		if got := (Watcher{ProcessName: in}).ProcessBaseName(); got != want {
			t.Fatalf("ProcessBaseName(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestNewIDSkipsExisting(t *testing.T) {
	cfg := Config{Watchers: []Watcher{{ID: "rule-001"}, {ID: "rule-002"}}}
	if got := cfg.NewID(); got != "rule-003" {
		t.Fatalf("NewID = %s, attendu rule-003", got)
	}
}

func TestStoreRoundTripAndBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	store := NewStore(path, nil)

	// Premiere lecture : le fichier par defaut doit etre cree.
	if _, err := store.Load(); err != nil {
		t.Fatalf("Load initial : %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("le fichier de configuration n'a pas ete cree : %v", err)
	}

	changed := 0
	store.OnChange(func(Config) { changed++ })

	err := store.Update(func(c *Config) error {
		c.PollIntervalSeconds = 7
		c.Upsert(Watcher{ID: c.NewID(), Name: "Test", ProcessName: "steam.exe",
			StartScript: "on.bat", StopScript: "off.bat", Enabled: true})
		return nil
	})
	if err != nil {
		t.Fatalf("Update : %v", err)
	}
	if changed != 1 {
		t.Fatalf("observateur appele %d fois, attendu 1", changed)
	}

	// Relecture depuis le disque via un magasin neuf.
	reloaded := NewStore(path, nil)
	if _, err := reloaded.Load(); err != nil {
		t.Fatalf("Load : %v", err)
	}
	cfg := reloaded.Config()
	if cfg.PollIntervalSeconds != 7 {
		t.Fatalf("intervalle relu = %g, attendu 7", cfg.PollIntervalSeconds)
	}
	if len(cfg.Watchers) != 1 || cfg.Watchers[0].Name != "Test" {
		t.Fatalf("regles relues incorrectes : %+v", cfg.Watchers)
	}

	// Une seconde ecriture doit produire une sauvegarde .bak.
	if err := store.Update(func(c *Config) error { c.PollIntervalSeconds = 9; return nil }); err != nil {
		t.Fatalf("Update 2 : %v", err)
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatalf("sauvegarde .bak absente : %v", err)
	}
}

func TestLoadAcceptsUTF8BOM(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	// Ce que produit un editeur regle sur "UTF-8 avec BOM".
	body := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"poll_interval_seconds":4,"watchers":[]}`)...)
	if err := os.WriteFile(path, body, 0o644); err != nil {
		t.Fatalf("ecriture : %v", err)
	}

	store := NewStore(path, nil)
	if _, err := store.Load(); err != nil {
		t.Fatalf("une marque UTF-8 ne doit pas empecher la lecture : %v", err)
	}
	if got := store.Config().PollIntervalSeconds; got != 4 {
		t.Fatalf("intervalle relu = %g, attendu 4", got)
	}
}

func TestLoadReportsUTF16Clearly(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	if err := os.WriteFile(path, []byte{0xFF, 0xFE, 0x7B, 0x00, 0x7D, 0x00}, 0o644); err != nil {
		t.Fatalf("ecriture : %v", err)
	}

	_, err := NewStore(path, nil).Load()
	if err == nil {
		t.Fatal("un fichier UTF-16 doit etre refuse")
	}
	if !strings.Contains(err.Error(), "UTF-16") {
		t.Fatalf("message peu explicite : %v", err)
	}
}

func TestConfigCloneIsDeep(t *testing.T) {
	cfg := Config{Watchers: []Watcher{{ID: "a", Name: "origine"}}}
	clone := cfg.Clone()
	clone.Watchers[0].Name = "modifie"

	if cfg.Watchers[0].Name != "origine" {
		t.Fatal("Clone doit copier la liste des regles en profondeur")
	}
}
