package main

import (
	"path/filepath"
	"testing"
)

func TestDisplayNormalized(t *testing.T) {
	cases := []struct{ in, want DisplaySettings }{
		{DisplaySettings{}, DisplaySettings{View: "grid", CardSize: cardSizeDefault, Sort: "name"}},
		{DisplaySettings{View: "list", CardSize: 250, Sort: "installed"}, DisplaySettings{View: "list", CardSize: 250, Sort: "installed"}},
		{DisplaySettings{View: "mosaique", CardSize: 5, Sort: "?"}, DisplaySettings{View: "grid", CardSize: cardSizeMin, Sort: "name"}},
		{DisplaySettings{View: "grid", CardSize: 9000, Sort: "source"}, DisplaySettings{View: "grid", CardSize: cardSizeMax, Sort: "source"}},
	}
	for _, c := range cases {
		if got := c.in.normalized(); got != c.want {
			t.Errorf("%+v : %+v, attendu %+v", c.in, got, c.want)
		}
	}
}

// Un ancien settings.json sans « display » prend l'affichage par défaut ;
// l'affichage et les favoris sont relus tels qu'enregistrés.
func TestDisplayAndFavoriteSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"steam":{"enabled":true}}`, 0)
	s, err := loadSettings(path)
	if err != nil || s.Display != (DisplaySettings{View: "grid", CardSize: cardSizeDefault, Sort: "name"}) {
		t.Fatalf("err=%v display=%+v", err, s.Display)
	}

	s.Display = DisplaySettings{View: "list", CardSize: 200, Sort: "installed"}
	s.Overrides = map[string]Override{"steam:570": {Favorite: true}}
	if err := saveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	out, err := loadSettings(path)
	if err != nil || out.Display != s.Display || !out.Overrides["steam:570"].Favorite {
		t.Fatalf("err=%v %+v", err, out)
	}
	if (Override{Favorite: true}).empty() {
		t.Fatal("un favori n'est pas une correction vide")
	}
}

// Le favori et la date d'installation arrivent sur le jeu.
func TestFavoriteAndInstallDate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Jeux")
	writeFile(t, filepath.Join(dir, "Jeu", "jeu.exe"), "", 5*mb)
	id := "dir:" + pathKey(filepath.Join(dir, "Jeu"))
	s := testSettings(func(s *Settings) {
		s.Other.Folders = []string{dir}
		s.Overrides = map[string]Override{id: {Favorite: true}}
	})
	games := scanAll(s, scanEnv{})
	if len(games) != 1 || !games[0].Favorite || games[0].InstalledAt == 0 {
		t.Fatalf("%+v", games)
	}
}
