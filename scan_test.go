package main

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeFile crée un fichier (et ses dossiers) d'une taille donnée.
func writeFile(t *testing.T, path string, content string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte(content)
	if size > len(data) {
		data = append(data, make([]byte, size-len(data))...)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

const mb = 1 << 20

// testSettings : réglages par défaut, avec les dossiers donnés.
func testSettings(change func(*Settings)) Settings {
	s := defaultSettings()
	if change != nil {
		change(&s)
	}
	return s
}

// captureLog envoie le journal dans un tampon pendant le test.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := logger
	logger = slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	t.Cleanup(func() { logger = old })
	return &buf
}

func TestFindExeCandidates(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]int // chemin relatif -> taille
		want  string
	}{
		{
			name: "Hollow Knight",
			files: map[string]int{
				"hollow_knight.exe":          600 * 1024,
				"UnityCrashHandler64.exe":    1 * mb,
				"unins000.exe":               3 * mb,
				"_CommonRedist/vcredist.exe": 14 * mb,
			},
			want: "hollow_knight.exe",
		},
		{
			// Unreal : l'exe à la racine (petit) relance Binaries\Win64\...-Shipping.exe.
			name: "Hogwarts Legacy",
			files: map[string]int{
				"HogwartsLegacy.exe":                                300 * 1024,
				"Phoenix/Binaries/Win64/HogwartsLegacy.exe":         90 * mb,
				"Engine/Binaries/Win64/CrashReportClient.exe":       20 * mb,
				"Engine/Extras/Redist/en-us/UE4PrereqSetup_x64.exe": 40 * mb,
			},
			want: "HogwartsLegacy.exe",
		},
		{
			name: "Grand Theft Auto V",
			files: map[string]int{
				"GTA5.exe":         60 * mb,
				"PlayGTAV.exe":     300 * 1024,
				"GTAVLauncher.exe": 20 * mb,
			},
			want: "GTA5.exe",
		},
		{
			// Aucun nom ne correspond : le plus gros exe à la racine l'emporte sur les outils.
			name: "Mon Jeu",
			files: map[string]int{
				"game.exe":         80 * mb,
				"config.exe":       90 * mb,
				"bin/x64/tool.exe": 5 * mb,
			},
			want: "game.exe",
		},
	}
	for _, c := range cases {
		dir := t.TempDir()
		for rel, size := range c.files {
			writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), "", size)
		}
		got := findExeCandidates(dir, c.name, false)
		if len(got) == 0 || filepath.ToSlash(got[0].Rel) != c.want {
			t.Errorf("%s : premier choix %v, attendu %s", c.name, got, c.want)
		}
		for _, g := range got {
			base := strings.ToLower(strings.TrimSuffix(filepath.Base(g.Rel), ".exe"))
			if excludedExe(base, c.name) || strings.Contains(g.Rel, "Redist") {
				t.Errorf("%s : %s aurait dû être écarté", c.name, g.Rel)
			}
		}
	}
}

func TestAcronym(t *testing.T) {
	for in, want := range map[string]string{
		"Grand Theft Auto V": "gtav",
		"Cyberpunk 2077":     "c2077",
		"Half-Life 2":        "hl2",
	} {
		if got := acronym(in); got != want {
			t.Errorf("acronym(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestCleanPathList(t *testing.T) {
	got := cleanPathList([]string{` "/games/a" `, "/games/a/", "/GAMES/A", "", "  ", "/games/b"})
	if strings.Join(got, "|") != "/games/a|/games/b" {
		t.Fatalf("got %q", got)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "settings.json")
	if s, err := loadSettings(path); err != nil || s.Steam.Path != "" || !s.Steam.Enabled {
		t.Fatalf("fichier absent : s=%+v err=%v", s, err)
	}
	in := testSettings(func(s *Settings) {
		s.Steam.Path = "/s"
		s.Other.Folders = []string{"/g"}
		s.Ubisoft.Registry = false
		s.Overrides = map[string]Override{"x": {Name: "N", Hidden: true}}
	})
	if err := saveSettings(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := loadSettings(path)
	if err != nil || out.Steam.Path != "/s" || out.Other.Folders[0] != "/g" || out.Ubisoft.Registry || !out.BattleNet.Registry ||
		out.Overrides["x"].Name != "N" || !out.Overrides["x"].Hidden {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

// Un faux PC complet : Steam sur un autre disque, jeux Epic déplacés à la main
// (le launcher les croit encore à l'ancien endroit), et un dossier de jeux en vrac.
func TestScanAll(t *testing.T) {
	root := t.TempDir()
	steam := filepath.Join(root, "E", "Steam")
	lib2 := filepath.Join(root, "F", "SteamLibrary")
	epicData := filepath.Join(root, "ProgramData", "Epic")
	epicGames := filepath.Join(root, "D", "Epic Games")
	others := filepath.Join(root, "D", "Jeux")

	// Steam : une bibliothèque dans le dossier de Steam, une autre déclarée dans libraryfolders.vdf.
	writeFile(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders" {
		"0" { "path" "`+steam+`" }
		"1" { "path" "`+lib2+`" }
	}`, 0)
	writeFile(t, filepath.Join(steam, "steamapps", "appmanifest_570.acf"),
		`"AppState" { "appid" "570" "name" "Dota 2" "StateFlags" "4" "installdir" "dota 2 beta" }`, 0)
	writeFile(t, filepath.Join(lib2, "steamapps", "appmanifest_1145360.acf"),
		`"AppState" { "appid" "1145360" "name" "Hades" "StateFlags" "4" "installdir" "Hades" }`, 0)
	writeFile(t, filepath.Join(lib2, "steamapps", "common", "Hades", "Hades.exe"), "", mb)

	// Epic : le manifeste pointe vers C:\ (ancien emplacement), le jeu est dans D:\Epic Games\Games\AlanWake2.
	writeFile(t, filepath.Join(epicData, "Manifests", "AAA.item"), `{
		"DisplayName": "Alan Wake 2", "AppName": "Dill", "MainGameAppName": "Dill",
		"CatalogNamespace": "ns", "CatalogItemId": "item", "AppCategories": ["games"],
		"InstallLocation": "C:\\Program Files\\Epic Games\\AlanWake2", "LaunchExecutable": "AlanWake2.exe"
	}`, 0)
	aw := filepath.Join(epicGames, "Games", "AlanWake2")
	writeFile(t, filepath.Join(aw, ".egstore", "123.mancpn"),
		`{"FormatVersion":0,"AppName":"Dill","CatalogNamespace":"ns","CatalogItemId":"item"}`, 0)
	writeFile(t, filepath.Join(aw, "AlanWake2.exe"), "", 50*mb)
	writeFile(t, filepath.Join(aw, "unins000.exe"), "", mb)
	// Un jeu Epic inconnu du launcher : son nom vient du dossier.
	writeFile(t, filepath.Join(epicGames, "Games", "Celeste", ".egstore", "9.mancpn"),
		`{"AppName":"Salt","CatalogNamespace":"n2","CatalogItemId":"i2"}`, 0)
	writeFile(t, filepath.Join(epicGames, "Games", "Celeste", "Celeste.exe"), "", 2*mb)
	writeFile(t, filepath.Join(epicGames, "DirectXRedist", "DXSETUP.exe"), "", mb)

	// Autres jeux : deux jeux, un dossier sans exe, et Hades en double (déjà trouvé par Steam).
	writeFile(t, filepath.Join(others, "Stardew_Valley", "Stardew Valley.exe"), "", 5*mb)
	writeFile(t, filepath.Join(others, "Stardew_Valley", "unins000.exe"), "", mb)
	writeFile(t, filepath.Join(others, "Doom Classic", "bin", "doom.exe"), "", mb)
	writeFile(t, filepath.Join(others, "Doom Classic", "bin", "setup.exe"), "", mb)
	writeFile(t, filepath.Join(others, "Musique", "notes.txt"), "", 10)

	s := testSettings(func(s *Settings) {
		s.Steam.Path = steam
		s.Epic.Folders = []string{epicGames}
		s.Other.Folders = []string{others, filepath.Join(lib2, "steamapps", "common")}
		s.Overrides = map[string]Override{
			"steam:570": {Name: "DotA"},
			"dir:" + pathKey(filepath.Join(others, "Doom Classic")): {Hidden: true},
		}
	})
	games := scanAll(s, scanEnv{EpicDataDir: epicData})

	byID := map[string]Game{}
	var names []string
	for _, g := range games {
		byID[g.ID] = g
		names = append(names, g.Name)
	}
	want := "Alan Wake 2|Celeste|Doom Classic|DotA|Hades|Stardew Valley"
	if strings.Join(names, "|") != want {
		t.Fatalf("jeux trouvés : %q\nattendu : %s", strings.Join(names, "|"), want)
	}

	if g := byID["steam:570"]; g.Name != "DotA" || g.DefaultName != "Dota 2" || g.LaunchURL != "steam://rungameid/570" || g.Exe != "" {
		t.Errorf("Dota : %+v", g)
	}
	if g := byID["steam:1145360"]; g.Source != "steam" {
		t.Errorf("Hades doit venir de Steam et pas du dossier « autres » : %+v", g)
	}
	if g := byID["epic:Dill"]; g.LaunchURL != "" || g.Exe != filepath.Join(aw, "AlanWake2.exe") || g.InstallDir != aw {
		t.Errorf("Alan Wake 2 (déplacé) doit être lancé par son exe : %+v", g)
	}
	if g := byID["epic:Salt"]; g.Name != "Celeste" || !strings.HasSuffix(g.Exe, "Celeste.exe") {
		t.Errorf("Celeste : %+v", g)
	}
	stardew := byID["dir:"+pathKey(filepath.Join(others, "Stardew_Valley"))]
	if stardew.Source != "other" || !strings.HasSuffix(stardew.Exe, "Stardew Valley.exe") {
		t.Errorf("Stardew : %+v", stardew)
	}
	doom := byID["dir:"+pathKey(filepath.Join(others, "Doom Classic"))]
	if !doom.Hidden || !strings.HasSuffix(doom.Exe, filepath.Join("bin", "doom.exe")) {
		t.Errorf("Doom : %+v", doom)
	}

	// Si le launcher Epic connaît le jeu à son vrai emplacement, on passe par Epic.
	writeFile(t, filepath.Join(epicData, "Manifests", "AAA.item"), `{
		"DisplayName": "Alan Wake 2", "AppName": "Dill", "MainGameAppName": "Dill",
		"CatalogNamespace": "ns", "CatalogItemId": "item", "AppCategories": ["games"],
		"InstallLocation": `+jsonString(aw)+`
	}`, 0)
	again := scanAll(s, scanEnv{EpicDataDir: epicData})
	for _, g := range again {
		if g.ID == "epic:Dill" && (g.LaunchURL == "" || g.Exe != "") {
			t.Errorf("Alan Wake 2 (connu du launcher) doit passer par Epic : %+v", g)
		}
	}
}

func TestExeOverride(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Jeux")
	writeFile(t, filepath.Join(dir, "Jeu", "jeu.exe"), "", 5*mb)
	writeFile(t, filepath.Join(dir, "Jeu", "tools", "other.exe"), "", mb)
	id := "dir:" + pathKey(filepath.Join(dir, "Jeu"))

	s := testSettings(func(s *Settings) {
		s.Other.Folders = []string{dir}
		s.Overrides = map[string]Override{id: {Exe: filepath.Join("tools", "other.exe")}}
	})
	games := scanAll(s, scanEnv{})
	if len(games) != 1 || games[0].Exe != filepath.Join(dir, "Jeu", "tools", "other.exe") {
		t.Fatalf("got %+v", games)
	}

	// Un exe choisi qui n'existe plus : retour au choix automatique.
	s.Overrides[id] = Override{Exe: "disparu.exe"}
	games = scanAll(s, scanEnv{})
	if games[0].Exe != filepath.Join(dir, "Jeu", "jeu.exe") {
		t.Fatalf("got %+v", games)
	}
}

func jsonString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// Les cas des captures d'écran : « Games » (Battle.net) et le dossier du
// launcher Ubisoft étaient pris pour des jeux.
func TestLaunchersAndContainers(t *testing.T) {
	root := t.TempDir()
	bnet := filepath.Join(root, "Battle.net")
	ubi := filepath.Join(root, "Ubisoft Game Launcher")

	// Dossier Battle.net : le launcher, et un dossier Games avec Call of Duty.
	writeFile(t, filepath.Join(bnet, "Battle.net", "Battle.net Launcher.exe"), "", 5*mb)
	writeFile(t, filepath.Join(bnet, "Battle.net", "Battle.net.15020", "Battle.net.exe"), "", 10*mb)
	cod := filepath.Join(bnet, "Games", "Call of Duty")
	writeFile(t, filepath.Join(cod, ".build.info"), "Branch!STRING:0|Product!STRING:0\n", 0)
	writeFile(t, filepath.Join(cod, "Call of Duty Launcher.exe"), "", 4*mb)
	writeFile(t, filepath.Join(cod, "_retail_", "cod.exe"), "", 410*mb)
	writeFile(t, filepath.Join(cod, "_retail_", "cod22", "cod22-cod.exe"), "", 481*mb)
	writeFile(t, filepath.Join(cod, "_retail_", "ReportCodBug.exe"), "", mb/3)
	writeFile(t, filepath.Join(cod, "_retail_", "bootstrapper.exe"), "", mb/5)
	writeFile(t, filepath.Join(cod, "_retail_", "BlizzardBrowser", "BlizzardBrowser.exe"), "", 2*mb)

	// Dossier du launcher Ubisoft : le launcher à la racine, les jeux dans games\.
	writeFile(t, filepath.Join(ubi, "upc.exe"), "", 20*mb)
	writeFile(t, filepath.Join(ubi, "SharePlay", "UbisoftSharePlay.exe"), "", 5*mb)
	xd := filepath.Join(ubi, "games", "XDefiant")
	writeFile(t, filepath.Join(xd, "XDefiant.exe"), "", 71*mb)
	writeFile(t, filepath.Join(xd, "XDefiant_BE.exe"), "", mb)
	writeFile(t, filepath.Join(xd, "launcherbe.exe"), "", mb/3)
	writeFile(t, filepath.Join(ubi, "games", "Far Cry 6", "bin", "FarCry6.exe"), "", 100*mb)

	env := scanEnv{Ubisoft: []storeInstall{
		{ID: "5266", Name: "Far Cry 6", Dir: filepath.Join(ubi, "games", "Far Cry 6")},
		{ID: "9999", Name: "Ancien jeu", Dir: filepath.Join(root, "C", "disparu")},
	}}
	logs := captureLog(t)
	games := scanAll(testSettings(func(s *Settings) { s.Other.Folders = []string{bnet, ubi} }), env)

	byName := map[string]Game{}
	for _, g := range games {
		byName[g.Name] = g
	}
	if len(games) != 3 {
		t.Fatalf("3 jeux attendus, trouvé %d : %+v", len(games), games)
	}
	if g := byName["Call of Duty"]; g.Source != "battlenet" || filepath.Base(g.Exe) != "Call of Duty Launcher.exe" {
		t.Errorf("Call of Duty : %+v", g)
	}
	if g := byName["XDefiant"]; g.Source != "other" || filepath.Base(g.Exe) != "XDefiant.exe" {
		t.Errorf("XDefiant : %+v", g)
	}
	if g := byName["Far Cry 6"]; g.Source != "ubisoft" || g.LaunchURL != "uplay://launch/5266/0" || g.Exe != "" {
		t.Errorf("Far Cry 6 doit passer par Ubisoft Connect : %+v", g)
	}

	report := logs.String()
	for _, want := range []string{"launcher Battle.net ignoré", "launcher Ubisoft Connect : seul son sous-dossier games", "dossier introuvable (déplacé ?)"} {
		if !strings.Contains(report, want) {
			t.Errorf("le journal devrait contenir %q : %s", want, report)
		}
	}
}

// Jeux Battle.net déclarés dans le registre.
func TestBattleNetRegistry(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Diablo IV")
	writeFile(t, filepath.Join(dir, ".build.info"), "", 0)
	writeFile(t, filepath.Join(dir, "Diablo IV Launcher.exe"), "", 4*mb)
	writeFile(t, filepath.Join(dir, "Diablo IV.exe"), "", 300*mb)
	games := scanAll(defaultSettings(), scanEnv{BattleNet: []storeInstall{{Name: "Diablo IV", Dir: dir}}})
	if len(games) != 1 || games[0].Source != "battlenet" || filepath.Base(games[0].Exe) != "Diablo IV Launcher.exe" {
		t.Fatalf("got %+v", games)
	}
}

// Jeux Epic : .mancpn avec BOM, et .egstore sans .mancpn.
func TestEpicFolderEdgeCases(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "Data")
	games := filepath.Join(root, "Epic", "Games")

	bom := "\xef\xbb\xbf"
	writeFile(t, filepath.Join(games, "Control", ".egstore", "a.mancpn"), bom+`{"AppName":"Calluna","CatalogNamespace":"n","CatalogItemId":"i"}`, 0)
	writeFile(t, filepath.Join(games, "Control", "Control.exe"), "", 5*mb)

	// Pas de .mancpn, mais le launcher connaît le jeu (à son ancien emplacement, même nom de dossier).
	writeFile(t, filepath.Join(games, "RDR2", ".egstore", "x.manifest"), "binaire", 0)
	writeFile(t, filepath.Join(games, "RDR2", "RDR2.exe"), "", 80*mb)
	writeFile(t, filepath.Join(data, "Manifests", "r.item"), `{"DisplayName":"Red Dead Redemption 2","AppName":"Heather",
		"CatalogNamespace":"ns","CatalogItemId":"it","InstallLocation":"C:\\Program Files\\Epic Games\\RDR2","LaunchExecutable":"RDR2.exe"}`, 0)

	// Ni .mancpn ni manifeste : reconnu par son dossier.
	writeFile(t, filepath.Join(games, "Inconnu", ".egstore", "y.manifest"), "binaire", 0)
	writeFile(t, filepath.Join(games, "Inconnu", "Inconnu.exe"), "", 5*mb)

	list := scanAll(testSettings(func(s *Settings) { s.Epic.Folders = []string{filepath.Join(root, "Epic")} }), scanEnv{EpicDataDir: data})
	got := map[string]string{}
	for _, g := range list {
		got[g.Name] = g.ID
	}
	if got["Control"] != "epic:Calluna" || got["Red Dead Redemption 2"] != "epic:Heather" || !strings.HasPrefix(got["Inconnu"], "dir:") {
		t.Fatalf("got %v", got)
	}
}
