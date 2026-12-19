package config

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
		if got := c.in.Normalized(); got != c.want {
			t.Errorf("%+v : %+v, attendu %+v", c.in, got, c.want)
		}
	}
}

// Un ancien settings.json sans « display » prend l'affichage par défaut ;
// l'affichage et les favoris sont relus tels qu'enregistrés.
func TestDisplayAndFavoriteSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"steam":{"enabled":true}}`, 0)
	s, err := Load(path)
	if err != nil || s.Display != (DisplaySettings{View: "grid", CardSize: cardSizeDefault, Sort: "name"}) {
		t.Fatalf("err=%v display=%+v", err, s.Display)
	}

	s.Display = DisplaySettings{View: "list", CardSize: 200, Sort: "installed"}
	s.Overrides = map[string]Override{"steam:570": {Favorite: true}}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || out.Display != s.Display || !out.Overrides["steam:570"].Favorite {
		t.Fatalf("err=%v %+v", err, out)
	}
	if (Override{Favorite: true}).Empty() {
		t.Fatal("un favori n'est pas une correction vide")
	}
}
