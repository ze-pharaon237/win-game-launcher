package library

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gamelauncher/internal/config"
	"gamelauncher/internal/game"
)

func TestCacheRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "games.json")
	games := []game.Game{
		{ID: "steam:570", Name: "Dota 2", DefaultName: "Dota 2", Source: "steam", Label: "Steam", Cover: "http://127.0.0.1:1234/covers/steam-570.jpg",
			InstallDir: `E:\Steam\steamapps\common\dota 2 beta`, LaunchURL: "steam://rungameid/570", SteamAppID: 570, InstalledAt: 1700000000},
		{ID: "epic:Dill", Name: "Alan Wake 2", DefaultName: "Alan Wake 2", Source: "epic", Favorite: true, LastPlayed: 5,
			LaunchURL: "com.epicgames.launcher://apps/x", RemoteCover: "https://cdn/x.jpg",
			Epic: &game.EpicCatalogItem{Title: "Alan Wake 2", Description: "…"}},
		{ID: "windows:a_b!c", Name: "Roblox", Source: "windows", AppID: "a_b!c", Store: &game.StoreProduct{Found: true, Title: "Roblox"}},
		{ID: `dir:d:\jeux\celeste`, Name: "Celeste", Source: "other", Exe: `D:\Jeux\Celeste\Celeste.exe`, Hidden: true},
	}
	data, err := EncodeCache(games)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveCache(path, data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Error("le fichier temporaire doit être renommé")
	}

	// Depuis le scan : Celeste mis en favori et lancé, Alan Wake 2 retiré des favoris (sans nouveau scan).
	s := config.Defaults()
	s.Overrides = map[string]config.Override{`dir:d:\jeux\celeste`: {Hidden: true, Favorite: true}}
	s.Played = map[string]int64{`dir:d:\jeux\celeste`: 42}

	got, err := LoadCache(path, s)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]game.Game, len(games))
	copy(want, games)
	for i := range want {
		want[i].Cover = "" // adresse du serveur local : refaite au démarrage
		want[i].Favorite = false
		want[i].LastPlayed = 0
	}
	want[3].Favorite, want[3].LastPlayed = true, 42
	if !reflect.DeepEqual(got, want) {
		t.Errorf("relu :\n%+v\nattendu :\n%+v", got, want)
	}
}

func TestLoadCacheMissingOrOld(t *testing.T) {
	dir := t.TempDir()
	got, err := LoadCache(filepath.Join(dir, "absent.json"), config.Defaults())
	if err != nil || got != nil {
		t.Errorf("fichier absent : %v, %v ; attendu : liste vide sans erreur", got, err)
	}
	old := filepath.Join(dir, "old.json")
	if err := os.WriteFile(old, []byte(`{"format":999,"games":[{"id":"x"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadCache(old, config.Defaults()); err == nil || got != nil {
		t.Errorf("autre format : %v, %v ; attendu : une erreur", got, err)
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"format":1,"games":[`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCache(bad, config.Defaults()); err == nil {
		t.Error("fichier coupé : erreur attendue")
	}
}
