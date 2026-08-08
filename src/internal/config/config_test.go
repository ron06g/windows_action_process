package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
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
		t.Fatalf("intervalle = %d, attendu 5", cfg.PollIntervalSeconds)
	}
	if !cfg.NotificationsEnabled {
		t.Fatal("notifications_enabled absent doit conserver la valeur par defaut (true)")
	}
	if cfg.InitDelaySeconds != DefaultInitDelaySeconds {
		t.Fatalf("delai d'init = %d, attendu %d", cfg.InitDelaySeconds, DefaultInitDelaySeconds)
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
		t.Fatalf("intervalle non corrige : %d", cfg.PollIntervalSeconds)
	}
	if cfg.InitDelaySeconds != DefaultInitDelaySeconds {
		t.Fatalf("delai d'init non corrige : %d", cfg.InitDelaySeconds)
	}
	if cfg.LogLevel != "info" {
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
		`steam.exe`:                       "steam.exe",
		`C:\Program Files\Steam\steam.exe`: "steam.exe",
		`"C:/jeux/app.exe"`:               "app.exe",
		``:                                "",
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
		t.Fatalf("intervalle relu = %d, attendu 7", cfg.PollIntervalSeconds)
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

func TestConfigCloneIsDeep(t *testing.T) {
	cfg := Config{Watchers: []Watcher{{ID: "a", Name: "origine"}}}
	clone := cfg.Clone()
	clone.Watchers[0].Name = "modifie"

	if cfg.Watchers[0].Name != "origine" {
		t.Fatal("Clone doit copier la liste des regles en profondeur")
	}
}
