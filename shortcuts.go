package main

import (
	"fmt"
	"strconv"
	"strings"
)

// ShortcutSettings : raccourcis clavier, sous la forme « Ctrl+Alt+G » ; vide =
// raccourci désactivé. Plein écran et compteur d'images agissent dans la
// fenêtre ; ShowWindow marche partout dans Windows (RegisterHotKey).
type ShortcutSettings struct {
	Fullscreen string `json:"fullscreen"` // plein écran (mode console)
	FPS        string `json:"fps"`        // compteur d'images par seconde
	ShowWindow string `json:"showWindow"` // faire apparaître la fenêtre au premier plan, même réduite
}

func defaultShortcuts() ShortcutSettings {
	return ShortcutSettings{Fullscreen: "F11", FPS: "F3", ShowWindow: "Ctrl+Alt+G"}
}

// Modificateurs de RegisterHotKey, dans l'ordre d'écriture.
const (
	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000
)

var shortcutMods = []struct {
	name string
	mod  uint32
}{{"Ctrl", modControl}, {"Alt", modAlt}, {"Shift", modShift}, {"Win", modWin}}

// shortcutKeys : touches acceptées et leur code de touche virtuelle Windows.
// Les noms sont ceux qu'écrit l'interface (même table côté JavaScript, d'après
// event.keyCode, qui suit la disposition du clavier comme RegisterHotKey).
var shortcutKeys = func() map[string]uint32 {
	m := map[string]uint32{
		"Space": 0x20, "Enter": 0x0D, "Tab": 0x09, "Insert": 0x2D, "Delete": 0x2E,
		"Home": 0x24, "End": 0x23, "PageUp": 0x21, "PageDown": 0x22,
		"Left": 0x25, "Up": 0x26, "Right": 0x27, "Down": 0x28,
		"Pause": 0x13, "ScrollLock": 0x91,
	}
	for c := 'A'; c <= 'Z'; c++ {
		m[string(c)] = uint32(c)
	}
	for c := '0'; c <= '9'; c++ {
		m[string(c)] = uint32(c)
		m["Num"+string(c)] = 0x60 + uint32(c-'0')
	}
	for i := 1; i <= 24; i++ {
		m["F"+strconv.Itoa(i)] = 0x70 + uint32(i-1)
	}
	return m
}()

// soloKey : touches utilisables sans modificateur. Les autres (lettres,
// chiffres, flèches…) servent à écrire ou à naviguer : il faut Ctrl, Alt ou Win.
func soloKey(key string) bool {
	if key == "Pause" || key == "ScrollLock" {
		return true
	}
	if strings.HasPrefix(key, "F") && len(key) > 1 {
		_, err := strconv.Atoi(key[1:])
		return err == nil
	}
	return false
}

type shortcut struct {
	mods uint32
	key  string
	vk   uint32
}

func (s shortcut) String() string {
	var parts []string
	for _, m := range shortcutMods {
		if s.mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, s.key), "+")
}

// parseShortcut lit « Ctrl+Alt+G » (casse et espaces libres, modificateurs dans n'importe quel ordre).
func parseShortcut(text string) (shortcut, error) {
	var s shortcut
	parts := strings.Split(text, "+")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if i < len(parts)-1 {
			found := false
			for _, m := range shortcutMods {
				if strings.EqualFold(p, m.name) || (m.mod == modControl && strings.EqualFold(p, "Control")) ||
					(m.mod == modShift && strings.EqualFold(p, "Maj")) {
					if s.mods&m.mod != 0 {
						return s, fmt.Errorf("« %s » : %s en double", text, m.name)
					}
					s.mods |= m.mod
					found = true
				}
			}
			if !found {
				return s, fmt.Errorf("« %s » : modificateur inconnu « %s » (Ctrl, Alt, Shift ou Win)", text, p)
			}
			continue
		}
		for name, vk := range shortcutKeys {
			if strings.EqualFold(p, name) {
				s.key, s.vk = name, vk
			}
		}
		if s.key == "" {
			return s, fmt.Errorf("« %s » : touche non prise en charge « %s »", text, p)
		}
	}
	if s.mods == 0 && !soloKey(s.key) {
		return s, fmt.Errorf("« %s » : une lettre, un chiffre ou une flèche seule servirait déjà à écrire ou à naviguer, "+
			"ajoute Ctrl, Alt ou Win (une touche F1 à F24 peut rester seule)", text)
	}
	if s.mods == modShift && !soloKey(s.key) {
		return s, fmt.Errorf("« %s » : Shift seul sert déjà à écrire, ajoute Ctrl, Alt ou Win", text)
	}
	return s, nil
}

// reservedShortcuts : touches déjà prises par l'appli.
var reservedShortcuts = map[string]string{
	"F5": "rechercher à nouveau les jeux", "Ctrl+F": "rechercher un jeu",
	"Ctrl+0": "taille normale des jaquettes", "F12": "réservée par Windows",
}

// normalized écrit chaque raccourci valide sous sa forme habituelle (« ctrl + alt + g » → « Ctrl+Alt+G »).
func (sc ShortcutSettings) normalized() ShortcutSettings {
	for _, p := range []*string{&sc.Fullscreen, &sc.FPS, &sc.ShowWindow} {
		*p = strings.TrimSpace(*p)
		if s, err := parseShortcut(*p); *p != "" && err == nil {
			*p = s.String()
		}
	}
	return sc
}

// check vérifie les raccourcis : touches connues, pas de doublon, pas de touche déjà prise.
func (sc ShortcutSettings) check() error {
	seen := map[string]string{}
	for _, f := range []struct{ what, text string }{
		{"plein écran", sc.Fullscreen}, {"compteur d'images", sc.FPS}, {"afficher la fenêtre", sc.ShowWindow},
	} {
		if f.text == "" {
			continue
		}
		s, err := parseShortcut(f.text)
		if err != nil {
			return fmt.Errorf("raccourci « %s » : %v", f.what, err)
		}
		key := s.String()
		if use, ok := reservedShortcuts[key]; ok {
			return fmt.Errorf("raccourci « %s » : %s est déjà pris (%s)", f.what, key, use)
		}
		if other, ok := seen[key]; ok {
			return fmt.Errorf("%s sert à la fois pour « %s » et « %s »", key, other, f.what)
		}
		seen[key] = f.what
	}
	return nil
}
