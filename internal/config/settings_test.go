package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCleanPathList(t *testing.T) {
	got := cleanPathList([]string{` "/games/a" `, "/games/a/", "/GAMES/A", "", "  ", "/games/b"})
	if strings.Join(got, "|") != "/games/a|/games/b" {
		t.Fatalf("got %q", got)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	if s, err := Load(path); err != nil || s.Steam.Path != "" || !s.Steam.Enabled {
		t.Fatalf("fichier absent : s=%+v err=%v", s, err)
	}
	in := testSettings(func(s *Settings) {
		s.Steam.Path = "/s"
		s.Other.Folders = []string{"/g"}
		s.Ubisoft.Registry = false
		s.Overrides = map[string]Override{"x": {Name: "N", Hidden: true}}
	})
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || out.Steam.Path != "/s" || out.Other.Folders[0] != "/g" || out.Ubisoft.Registry || !out.BattleNet.Registry ||
		out.Overrides["x"].Name != "N" || !out.Overrides["x"].Hidden {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestLegacySettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"steamPath":"/s","epicFolders":["/e"],"gameFolders":["/g"],"overrides":{"x":{"name":"N"}}}`, 0)
	s, err := Load(path)
	if err != nil || s.Steam.Path != "/s" || s.Epic.Folders[0] != "/e" || s.Other.Folders[0] != "/g" ||
		s.Overrides["x"].Name != "N" || !s.Steam.Enabled || !s.Ubisoft.Registry || !s.Covers.SteamSearch || s.Log.Level != "info" {
		t.Fatalf("s=%+v err=%v", s, err)
	}
}

func TestWindowsSettingsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	// Fichier d'une version précédente : ni « windows » ni « launch ».
	if err := os.WriteFile(path, []byte(`{"steam":{"enabled":true},"log":{"level":"info"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || !s.Windows.Enabled || !s.Launch.Minimize {
		t.Fatalf("valeurs par défaut : %+v %v", s, err)
	}
	s.Launch.Minimize = false
	s.Windows.Apps = []string{" shell:AppsFolder\\" + robloxAppID, robloxAppID}
	s = s.Normalized()
	if len(s.Windows.Apps) != 1 || s.Windows.Apps[0] != robloxAppID {
		t.Fatalf("AppId nettoyés : %q", s.Windows.Apps)
	}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if back, _ := Load(path); back.Launch.Minimize || len(back.Windows.Apps) != 1 {
		t.Fatalf("relu : %+v", back)
	}
}

// Effets activés par défaut, et relus tels qu'enregistrés.
func TestEffectsDefaults(t *testing.T) {
	e := Defaults().Effects
	if !e.LaunchAnimation || !e.GameColor || !e.Tilt || !e.Cascade || !e.ConsoleMotion || !e.Recent {
		t.Errorf("effets par défaut : %+v", e)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"effects":{"tilt":false},"display":{"sort":"played"}}`), 0o644)
	got, err := Load(path)
	if err != nil || got.Effects.Tilt || !got.Effects.Cascade || got.Display.Sort != "played" {
		t.Errorf("relu : %+v %v", got, err)
	}
}

func TestUpdateAndWatchDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	// Réglages d'une version précédente : sans « updates » ni « watchGames ».
	writeFile(t, path, `{"system":{"tray":true}}`, 0)
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s = s.Normalized()
	if !s.System.WatchGames || !s.Updates.Auto || s.Updates.When != "daily" || s.Updates.Action != "notify" {
		t.Errorf("valeurs par défaut : system=%+v updates=%+v", s.System, s.Updates)
	}
	s.Updates = UpdateSettings{Auto: false, When: "hourly", Action: "install"}
	if n := s.Normalized().Updates; n.Auto || n.When != "daily" || n.Action != "notify" {
		t.Errorf("valeurs inconnues : %+v", n)
	}
	for when, want := range map[string]time.Duration{"startup": 0, "1h": time.Hour, "6h": 6 * time.Hour, "daily": 24 * time.Hour} {
		if got := (UpdateSettings{When: when}).Interval(); got != want {
			t.Errorf("Interval(%s) = %v", when, got)
		}
	}
}

func TestGamepadSettings(t *testing.T) {
	d := Defaults().Gamepad
	if d.Toggle || d.Trigger != "press" || d.HoldMs != 1000 || d.Hold() != 0 {
		t.Fatalf("par défaut : %+v (hold %v)", d, d.Hold())
	}
	s := testSettings(func(s *Settings) { s.Gamepad = GamepadSettings{Toggle: true, Trigger: "hold", HoldMs: 2000} }).Normalized()
	if s.Gamepad.Hold() != 2*time.Second {
		t.Fatalf("maintien 2 s : %+v (hold %v)", s.Gamepad, s.Gamepad.Hold())
	}
	// Valeurs inconnues (fichier modifié à la main) : celles par défaut.
	s = testSettings(func(s *Settings) { s.Gamepad = GamepadSettings{Toggle: true, Trigger: "double", HoldMs: 42} }).Normalized()
	if s.Gamepad != (GamepadSettings{Toggle: true, Trigger: "press", HoldMs: 1000}) {
		t.Fatalf("valeurs inconnues : %+v", s.Gamepad)
	}
	// Ancien settings.json, sans la clé : désactivé.
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"system":{"tray":true}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(path); err != nil || s.Gamepad != Defaults().Gamepad {
		t.Fatalf("sans clé gamepad : %+v err=%v", s.Gamepad, err)
	}
}
