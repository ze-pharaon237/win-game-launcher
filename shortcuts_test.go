package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseShortcut(t *testing.T) {
	ok := map[string]struct {
		want string
		mods uint32
		vk   uint32
	}{
		"F11":             {"F11", 0, 0x7A},
		"f3":              {"F3", 0, 0x72},
		"Ctrl+Alt+G":      {"Ctrl+Alt+G", modControl | modAlt, 'G'},
		" alt + ctrl + g": {"Ctrl+Alt+G", modControl | modAlt, 'G'},
		"Win+Shift+1":     {"Shift+Win+1", modShift | modWin, '1'},
		"Control+Num5":    {"Ctrl+Num5", modControl, 0x65},
		"Maj+F2":          {"Shift+F2", modShift, 0x71},
		"Ctrl+Up":         {"Ctrl+Up", modControl, 0x26},
		"Pause":           {"Pause", 0, 0x13},
	}
	for in, w := range ok {
		s, err := parseShortcut(in)
		if err != nil || s.String() != w.want || s.mods != w.mods || s.vk != w.vk {
			t.Errorf("parseShortcut(%q) = %v (%#x, %#x), %v ; attendu %s (%#x, %#x)", in, s, s.mods, s.vk, err, w.want, w.mods, w.vk)
		}
	}
	for _, in := range []string{"", "G", "Shift+G", "Ctrl+", "Hyper+G", "Ctrl+Ctrl+G", "Ctrl+Ç", "Up"} {
		if _, err := parseShortcut(in); err == nil {
			t.Errorf("parseShortcut(%q) accepté", in)
		}
	}
}

func TestShortcutsCheck(t *testing.T) {
	if err := defaultShortcuts().check(); err != nil {
		t.Fatalf("raccourcis par défaut refusés : %v", err)
	}
	if err := (ShortcutSettings{}).check(); err != nil {
		t.Fatalf("raccourcis désactivés refusés : %v", err)
	}
	bad := map[string]ShortcutSettings{
		"en double": {Fullscreen: "F11", FPS: "f11"},
		"déjà pris": {FPS: "F5"},
		"Windows":   {ShowWindow: "F12"},
		"touche":    {ShowWindow: "Ctrl+?"},
	}
	for what, sc := range bad {
		if err := sc.check(); err == nil {
			t.Errorf("%s : accepté (%+v)", what, sc)
		}
	}
}

func TestShortcutSettingsDefaults(t *testing.T) {
	// Ancien settings.json sans raccourcis ni options du mode console : valeurs par défaut.
	s := defaultSettings()
	if err := json.Unmarshal([]byte(`{"effects":{"tilt":false}}`), &s); err != nil {
		t.Fatal(err)
	}
	s = s.normalized()
	if s.Shortcuts != defaultShortcuts() {
		t.Errorf("raccourcis = %+v", s.Shortcuts)
	}
	e := s.Effects
	if e.Tilt || e.ConsoleShape != "flat" || !e.Wave || !e.DepthOfField || !e.Inertia || e.MotionBlur ||
		!e.DirectionalBg || !e.Reflection || e.Lift != liftDefault ||
		e.Scale != scaleDefault || e.NeighborScale != neighborScaleDefault {
		t.Errorf("effets = %+v", e)
	}
	// Raccourci vidé : désactivé, et il le reste.
	s.Shortcuts.FPS = ""
	s.Effects.ConsoleShape = "spirale"
	s.Effects.Lift = 0   // 0 : pas de surélévation, et non la valeur par défaut
	s.Effects.Scale = 80 // ramené au maximum
	data, _ := json.Marshal(s)
	var back Settings = defaultSettings()
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	back = back.normalized()
	if back.Shortcuts.FPS != "" || back.Effects.ConsoleShape != "flat" || back.Effects.Lift != 0 || back.Effects.Scale != scaleMax {
		t.Errorf("après relecture : %+v, forme %q", back.Shortcuts, back.Effects.ConsoleShape)
	}
	if !strings.Contains(string(data), `"showWindow":"Ctrl+Alt+G"`) {
		t.Errorf("settings.json sans raccourci global : %s", data)
	}
}

func TestSystemSettingsDefaults(t *testing.T) {
	// Ancien settings.json sans paramètres « Système » : icône de notification et
	// anti-veille en mode console, sans démarrage avec Windows ni fenêtre cachée au clic.
	s := defaultSettings()
	if err := json.Unmarshal([]byte(`{"launch":{"minimize":false}}`), &s); err != nil {
		t.Fatal(err)
	}
	want := SystemSettings{Tray: true, StartHidden: true, KeepAwake: true, KeepScreenOn: true}
	if s.normalized().System != want {
		t.Errorf("système = %+v", s.System)
	}
	// Tout désactivé : relu tel quel.
	s.System = SystemSettings{}
	data, _ := json.Marshal(s)
	back := defaultSettings()
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if back.System != (SystemSettings{}) {
		t.Errorf("après relecture : %+v", back.System)
	}
}
