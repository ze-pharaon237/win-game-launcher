package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exe à 4 niveaux de profondeur (cas WorldWarZ), dans un jeu Epic sans .mancpn.
func TestDeepExe(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Epic Games")
	wwz := filepath.Join(root, "Games", "WorldWarZ")
	writeFile(t, filepath.Join(wwz, ".egstore", "x.manifest"), "", 0)
	writeFile(t, filepath.Join(wwz, "Binaries", "Win64", "Retail", "Bin", "wwzRetailEgs.exe"), "", 120*mb)
	writeFile(t, filepath.Join(wwz, "Binaries", "Win64", "Retail", "Bin", "CrashSender.exe"), "", 2*mb)

	games := scanAll(testSettings(func(s *Settings) { s.Epic.Folders = []string{root} }), scanEnv{})
	if len(games) != 1 || games[0].Name != "World War Z" || filepath.Base(games[0].Exe) != "wwzRetailEgs.exe" {
		t.Fatalf("got %+v", games)
	}
}

// Elden Ring : l'exe est dans Game\, à côté de dossiers bonus (artbook, guide).
// Far Cry 6 : l'exe est dans bin\. Aucun des deux ne doit être découpé en plusieurs jeux.
func TestGameWithoutRootExe(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Jeux")
	er := filepath.Join(root, "ELDEN RING")
	writeFile(t, filepath.Join(er, "Game", "eldenring.exe"), "", 80*mb)
	writeFile(t, filepath.Join(er, "Game", "start_protected_game.exe"), "", mb/2)
	writeFile(t, filepath.Join(er, "ERD_ArtbookOST", "ELDEN RING Shadow of the Erdtree Digital Artbook & Original Soundtrack.exe"), "", 300*mb)
	writeFile(t, filepath.Join(er, "ArtbookOST", "ELDEN RING Digital Artbook & Soundtrack.exe"), "", 300*mb)
	writeFile(t, filepath.Join(er, "AdvGuide", "ELDEN RING Adventure Guide.exe"), "", 200*mb)
	fc := filepath.Join(root, "Far Cry 6")
	writeFile(t, filepath.Join(fc, "bin", "FarCry6.exe"), "", 100*mb)
	writeFile(t, filepath.Join(fc, "Support", "Readme", "readme.exe"), "", mb)
	writeFile(t, filepath.Join(fc, "EasyAntiCheat", "EasyAntiCheat_EOS_Setup.exe"), "", mb)

	games := scanAll(testSettings(func(s *Settings) { s.Other.Folders = []string{root} }), scanEnv{})
	got := map[string]string{}
	for _, g := range games {
		got[g.Name] = filepath.ToSlash(strings.TrimPrefix(g.Exe, g.InstallDir))
	}
	want := map[string]string{"ELDEN RING": "/Game/start_protected_game.exe", "Far Cry 6": "/bin/FarCry6.exe"}
	if len(got) != 2 || got["ELDEN RING"] != want["ELDEN RING"] || got["Far Cry 6"] != want["Far Cry 6"] {
		t.Fatalf("got %v, attendu %v", got, want)
	}
	for _, c := range findExeCandidates(er, "ELDEN RING", false) {
		if strings.Contains(c.Rel, "Artbook") || strings.Contains(c.Rel, "Guide") {
			t.Errorf("contenu bonus proposé comme exe : %s", c.Rel)
		}
	}
}

func TestExtras(t *testing.T) {
	for name, want := range map[string]bool{
		"ERD_ArtbookOST": true, "ArtbookOST": true, "AdvGuide": true, "Soundtrack": true,
		"Game": false, "bin": false, "Ghost Recon": false, "Hostile": false,
	} {
		if got := isExtras(name); got != want {
			t.Errorf("isExtras(%q) = %v, attendu %v", name, got, want)
		}
	}
	// Un jeu dont le nom contient un de ces mots reste trouvable.
	dir := filepath.Join(t.TempDir(), "Comic Jumper")
	writeFile(t, filepath.Join(dir, "ComicJumper.exe"), "", 20*mb)
	if c := findExeCandidates(dir, "Comic Jumper", false); len(c) != 1 {
		t.Errorf("Comic Jumper : %v", c)
	}
}

func TestFolderGameName(t *testing.T) {
	for in, want := range map[string]string{
		"WorldWarZ": "World War Z", "XDefiant": "XDefiant", "Hollow_Knight": "Hollow Knight",
		"FarCry6": "Far Cry 6", "rocketleague": "rocketleague", "ELDEN RING": "ELDEN RING", "Half-Life": "Half-Life",
	} {
		if got := folderGameName(in); got != want {
			t.Errorf("folderGameName(%q) = %q, attendu %q", in, got, want)
		}
	}
}

// Chaque launcher peut être désactivé, et a ses propres dossiers.
func TestStoreToggles(t *testing.T) {
	root := t.TempDir()
	steam := filepath.Join(root, "Steam")
	writeFile(t, filepath.Join(steam, "steamapps", "appmanifest_1.acf"), `"AppState" { "appid" "1" "name" "S" "StateFlags" "4" "installdir" "S" }`, 0)
	bnet := filepath.Join(root, "BNet")
	writeFile(t, filepath.Join(bnet, "Overwatch", "Overwatch Launcher.exe"), "", 4*mb) // sans .build.info
	writeFile(t, filepath.Join(bnet, "Overwatch", "_retail_", "Overwatch.exe"), "", 200*mb)
	ubiReg := filepath.Join(root, "UbiReg", "AC")
	writeFile(t, filepath.Join(ubiReg, "AC.exe"), "", 50*mb)
	env := scanEnv{Ubisoft: []storeInstall{{ID: "7", Name: "Assassin's Creed", Dir: ubiReg}}}

	s := testSettings(func(s *Settings) {
		s.Steam.Path = steam
		s.BattleNet.Folders = []string{bnet}
	})
	sources := func(games []Game) string {
		var out []string
		for _, g := range games {
			out = append(out, g.Source+":"+g.Name)
		}
		return strings.Join(out, ",")
	}

	games := scanAll(s, env)
	if got := sources(games); got != "ubisoft:Assassin's Creed,battlenet:Overwatch,steam:S" {
		t.Fatalf("tout activé : %s", got)
	}
	for _, g := range games {
		if g.Source == "battlenet" && filepath.Base(g.Exe) != "Overwatch Launcher.exe" {
			t.Errorf("Battle.net doit passer par le Launcher.exe : %s", g.Exe)
		}
	}

	s.Steam.Enabled = false
	s.Ubisoft.Registry = false
	s.BattleNet.Enabled = false
	if got := sources(scanAll(s, env)); got != "" {
		t.Fatalf("tout désactivé : %s", got)
	}
}

func TestLegacySettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	writeFile(t, path, `{"steamPath":"/s","epicFolders":["/e"],"gameFolders":["/g"],"overrides":{"x":{"name":"N"}}}`, 0)
	s, err := loadSettings(path)
	if err != nil || s.Steam.Path != "/s" || s.Epic.Folders[0] != "/e" || s.Other.Folders[0] != "/g" ||
		s.Overrides["x"].Name != "N" || !s.Steam.Enabled || !s.Ubisoft.Registry || !s.Covers.SteamSearch || s.Log.Level != "info" {
		t.Fatalf("s=%+v err=%v", s, err)
	}
}

func TestBestSteamMatch(t *testing.T) {
	items := []steamSearchItem{
		{4435490, "Call of Duty®: Modern Warfare® 4", "app"},
		{1938090, "Call of Duty®", "app"},
	}
	if it, tier, ok := bestSteamMatch([]string{"Call of Duty"}, items); !ok || it.ID != 1938090 || tier != 0 {
		t.Errorf("Call of Duty : %v %d %v", it, tier, ok)
	}
	if _, _, ok := bestSteamMatch([]string{"Call of"}, items); ok {
		t.Error("un nom partiel ne doit pas être accepté")
	}
}

// Les cas réels signalés, avec les réponses du Steam Store.
func TestMatchTier(t *testing.T) {
	cases := []struct {
		name, steam string
		want        int
	}{
		{"Bus Simulator 27", "Bus Simulator 27", 0},
		{"skate.", "skate.", 0},
		{"Forza Horizon 6", "Forza Horizon 6", 0},
		{"Far Cry 6", "Far Cry® 6", 0},
		{"Age of Empires IV", "Age of Empires IV: Anniversary Edition", 1},
		{"Horizon Forbidden West", "Horizon Forbidden West™ Complete Edition", 1},
		{"Horizon Forbiden West", "Horizon Forbidden West™ Complete Edition", 2},
		{"Taxi Life - A City Friving Simulator", "Taxi Life: A City Driving Simulator", 2},
		// À refuser
		{"Alan Wake 2", "Alan Wake", -1},
		{"Age of Empires IV", "Age of Empires IV: Raiders of the North", -1},
		{"Bus Simulator 27", "Bus Simulator 27: Deluxe Pack", -1},
		{"Forza Horizon 6", "Forza Horizon 5", -1},
		{"Forza Horizon 6", "Forza Horizon 6 Premium Upgrade", -1},
		{"Inside", "Insider", -1},
		{"Horizon Forbiden West", "Horizon Zero Dawn™ Complete Edition", -1},
	}
	for _, c := range cases {
		if got := matchTier(c.name, c.steam); got != c.want {
			t.Errorf("matchTier(%q, %q) = %d, attendu %d", c.name, c.steam, got, c.want)
		}
	}
}

func TestCoverQueries(t *testing.T) {
	got := coverQueries(Game{Name: "Taxi Life - A City Friving Simulator"})
	if len(got) > coverMaxQueries || got[0] != "Taxi Life - A City Friving Simulator" || got[1] != "Taxi Life" {
		t.Errorf("got %q", got)
	}
	got = coverQueries(Game{Name: "Horizon Forbiden West"})
	if strings.Join(got, "|") != "Horizon Forbiden West|Horizon Forbiden|Horizon" {
		t.Errorf("got %q", got)
	}
}

// Recherche de jaquettes contre un faux Steam Store.
func TestLookupCover(t *testing.T) {
	var terms []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		term := r.URL.Query().Get("term")
		terms = append(terms, term)
		items := []steamSearchItem{}
		if term == "Rocket League" {
			items = append(items, steamSearchItem{252950, "Rocket League®", "app"})
		}
		json.NewEncoder(w).Encode(map[string]any{"items": items})
	}))
	defer srv.Close()
	old, oldPause := steamSearchURL, coverQueryPause
	steamSearchURL, coverQueryPause = srv.URL, 0
	defer func() { steamSearchURL, coverQueryPause = old, oldPause }()

	cache := loadCoverCache(filepath.Join(t.TempDir(), "covers.json"))
	g := Game{ID: "dir:x", Name: "rocketleague", Source: "epic", Exe: `D:\Games\rocketleague\Binaries\Win64\RocketLeague.exe`}
	if filepath.Separator == '/' {
		g.Exe = "/games/rocketleague/Binaries/Win64/RocketLeague.exe"
	}
	id, err := lookupCover(http.DefaultClient, cache, g)
	if err != nil || id != 252950 {
		t.Fatalf("id=%d err=%v recherches=%v", id, err, terms)
	}

	// Le cache évite de redemander, et se relit depuis le disque.
	reloaded := loadCoverCache(cache.path)
	games := []Game{g, {ID: "dir:y", Name: "Inconnu", Source: "other"}, {ID: "steam:1", Name: "S", Source: "steam", SteamAppID: 1}}
	todo := applyCachedCovers(games, reloaded, time.Now())
	if games[0].SteamAppID != 252950 || len(todo) != 1 || todo[0].ID != "dir:y" {
		t.Fatalf("appid=%d todo=%+v", games[0].SteamAppID, todo)
	}
	// Un jeu introuvable n'est pas redemandé avant 7 jours.
	if _, err := lookupCover(http.DefaultClient, reloaded, todo[0]); err != nil {
		t.Fatal(err)
	}
	if todo := applyCachedCovers([]Game{{ID: "dir:y", Name: "Inconnu"}}, reloaded, time.Now()); len(todo) != 0 {
		t.Errorf("introuvable récent redemandé : %+v", todo)
	}
	if todo := applyCachedCovers([]Game{{ID: "dir:y", Name: "Inconnu"}}, reloaded, time.Now().Add(coverRetryAfter+time.Hour)); len(todo) != 1 {
		t.Errorf("introuvable ancien non redemandé")
	}
}

func TestLogFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	old := logger
	defer func() { logger = old }()
	setupLogging(LogSettings{Dir: dir, Level: "warn"}, "/ignored")
	logInfo("test", "", "ne doit pas apparaître")
	logWarn("test", "C:\\x", "visible %d", 42)
	logFile.setDir(t.TempDir()) // ferme le fichier

	name := logFileName(time.Now())
	if !strings.HasPrefix(name, "game-launcher-") || len(name) != len("game-launcher-2026-12-18T15.log") {
		t.Fatalf("nom : %s", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "visible 42") || strings.Contains(string(data), "ne doit pas") {
		t.Fatalf("contenu : %s", data)
	}
}

func TestRateLimitAndCacheVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	old := steamSearchURL
	steamSearchURL = srv.URL
	defer func() { steamSearchURL = old }()
	if _, err := steamSearch(http.DefaultClient, "x"); err != errRateLimited {
		t.Fatalf("err = %v", err)
	}

	// Un cache de l'ancienne version oublie ses « introuvables », garde ses trouvailles.
	path := filepath.Join(t.TempDir(), "covers.json")
	writeFile(t, path, `{"entries":{"skate":{"appId":0,"checked":"2026-12-18T10:00:00Z"},"hades":{"appId":1145360,"checked":"2026-12-18T10:00:00Z"}}}`, 0)
	c := loadCoverCache(path)
	if _, ok := c.get("skate."); ok {
		t.Error("ancien introuvable gardé")
	}
	if e, ok := c.get("Hades"); !ok || e.AppID != 1145360 {
		t.Error("ancienne trouvaille perdue")
	}
}

// L'étiquette d'un jeu « autre » est le nom du dossier configuré, casse comprise.
func TestOtherLabel(t *testing.T) {
	root := t.TempDir()
	gog := filepath.Join(root, "games", "gOg")
	writeFile(t, filepath.Join(gog, "Celeste", "Celeste.exe"), "", 5*mb)
	writeFile(t, filepath.Join(gog, "Diablo", ".build.info"), "", 0)
	writeFile(t, filepath.Join(gog, "Diablo", "Diablo Launcher.exe"), "", 5*mb)
	games := scanAll(testSettings(func(s *Settings) { s.Other.Folders = []string{gog} }), scanEnv{})
	labels := map[string]string{}
	for _, g := range games {
		labels[g.Name] = g.Label
	}
	if labels["Celeste"] != "gOg" || labels["Diablo"] != "Battle.net" {
		t.Fatalf("got %v", labels)
	}
}
