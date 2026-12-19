package library

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/media"
)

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

	s := testSettings(func(s *config.Settings) {
		s.Steam.Path = steam
		s.Epic.Folders = []string{epicGames}
		s.Other.Folders = []string{others, filepath.Join(lib2, "steamapps", "common")}
		s.Overrides = map[string]config.Override{
			"steam:570": {Name: "DotA"},
			"dir:" + files.PathKey(filepath.Join(others, "Doom Classic")): {Hidden: true},
		}
	})
	games := Scan(s, Env{EpicDataDir: epicData})

	byID := map[string]game.Game{}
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
	stardew := byID["dir:"+files.PathKey(filepath.Join(others, "Stardew_Valley"))]
	if stardew.Source != "other" || !strings.HasSuffix(stardew.Exe, "Stardew Valley.exe") {
		t.Errorf("Stardew : %+v", stardew)
	}
	doom := byID["dir:"+files.PathKey(filepath.Join(others, "Doom Classic"))]
	if !doom.Hidden || !strings.HasSuffix(doom.Exe, filepath.Join("bin", "doom.exe")) {
		t.Errorf("Doom : %+v", doom)
	}

	// Si le launcher Epic connaît le jeu à son vrai emplacement, on passe par Epic.
	writeFile(t, filepath.Join(epicData, "Manifests", "AAA.item"), `{
		"DisplayName": "Alan Wake 2", "AppName": "Dill", "MainGameAppName": "Dill",
		"CatalogNamespace": "ns", "CatalogItemId": "item", "AppCategories": ["games"],
		"InstallLocation": `+jsonString(aw)+`
	}`, 0)
	again := Scan(s, Env{EpicDataDir: epicData})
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
	id := "dir:" + files.PathKey(filepath.Join(dir, "Jeu"))

	s := testSettings(func(s *config.Settings) {
		s.Other.Folders = []string{dir}
		s.Overrides = map[string]config.Override{id: {Exe: filepath.Join("tools", "other.exe")}}
	})
	games := Scan(s, Env{})
	if len(games) != 1 || games[0].Exe != filepath.Join(dir, "Jeu", "tools", "other.exe") {
		t.Fatalf("got %+v", games)
	}

	// Un exe choisi qui n'existe plus : retour au choix automatique.
	s.Overrides[id] = config.Override{Exe: "disparu.exe"}
	games = Scan(s, Env{})
	if games[0].Exe != filepath.Join(dir, "Jeu", "jeu.exe") {
		t.Fatalf("got %+v", games)
	}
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

	env := Env{Ubisoft: []game.Install{
		{ID: "5266", Name: "Far Cry 6", Dir: filepath.Join(ubi, "games", "Far Cry 6")},
		{ID: "9999", Name: "Ancien jeu", Dir: filepath.Join(root, "C", "disparu")},
	}}
	logs := captureLog(t)
	games := Scan(testSettings(func(s *config.Settings) { s.Other.Folders = []string{bnet, ubi} }), env)

	byName := map[string]game.Game{}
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
	games := Scan(config.Defaults(), Env{BattleNet: []game.Install{{Name: "Diablo IV", Dir: dir}}})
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

	list := Scan(testSettings(func(s *config.Settings) { s.Epic.Folders = []string{filepath.Join(root, "Epic")} }), Env{EpicDataDir: data})
	got := map[string]string{}
	for _, g := range list {
		got[g.Name] = g.ID
	}
	if got["Control"] != "epic:Calluna" || got["Red Dead Redemption 2"] != "epic:Heather" || !strings.HasPrefix(got["Inconnu"], "dir:") {
		t.Fatalf("got %v", got)
	}
}

// Le favori et la date d'installation arrivent sur le jeu.
func TestFavoriteAndInstallDate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Jeux")
	writeFile(t, filepath.Join(dir, "Jeu", "jeu.exe"), "", 5*mb)
	id := "dir:" + files.PathKey(filepath.Join(dir, "Jeu"))
	s := testSettings(func(s *config.Settings) {
		s.Other.Folders = []string{dir}
		s.Overrides = map[string]config.Override{id: {Favorite: true}}
	})
	games := Scan(s, Env{})
	if len(games) != 1 || !games[0].Favorite || games[0].InstalledAt == 0 {
		t.Fatalf("%+v", games)
	}
}

// Un PC avec le nouveau launcher Epic : aucun .mancpn dans les jeux, les jeux sont
// retrouvés dans installations.jsonl par leur dossier ou par .egstore\<installationId>.manifest.
func TestScanEpicNewLauncher(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "AppData", "Local", "com.epicgames.eglv2")
	games := filepath.Join(root, "D", "Epic Games", "Games")
	rl := filepath.Join(games, "rocketleague")
	moved := filepath.Join(games, "Fortnite") // déplacé à la main : le launcher le croit sur C:
	unknown := filepath.Join(games, "Inconnu")

	writeFile(t, filepath.Join(rl, ".egstore", "A1.manifest"), "binaire", 0)
	writeFile(t, filepath.Join(rl, "Binaries", "Win64", "RocketLeague.exe"), "", 40*mb)
	writeFile(t, filepath.Join(moved, ".egstore", "f9.manifest"), "binaire", 0)
	writeFile(t, filepath.Join(moved, "FortniteGame", "Binaries", "Win64", "FortniteLauncher.exe"), "", 5*mb)
	writeFile(t, filepath.Join(unknown, ".egstore", "zz.manifest"), "binaire", 0)
	writeFile(t, filepath.Join(unknown, "Inconnu.exe"), "", 5*mb)

	writeFile(t, filepath.Join(data, "installations.jsonl"), `{"version":1,"entries":0}
{"installationId":"A1","complete":false,"dir":`+jsonString(rl)+`,"namespace":"ns1","itemId":"it1","artifactId":"Sugar","launchExecutable":"Binaries\\Win64\\RocketLeague.exe"}
{"installationId":"A1","complete":true,"dir":`+jsonString(rl)+`,"namespace":"ns1","itemId":"it1","artifactId":"Sugar","launchExecutable":"Binaries\\Win64\\RocketLeague.exe"}
{"installationId":"F9","complete":true,"dir":"C:\\Program Files\\Epic Games\\Fortnite","namespace":"fn","itemId":"it2","artifactId":"Fortnite","launchExecutable":"FortniteGame/Binaries/Win64/FortniteLauncher.exe"}
{"installationId":"D3","parentInstallationId":"A1","complete":true,"dir":`+jsonString(rl)+`,"namespace":"ns1","itemId":"dlc","artifactId":"SugarDLC"}
`, 0)
	writeFile(t, filepath.Join(data, "cache", "prod", "catalog-cache.json"), `{"items":{
		"it1":{"item":{"title":"Rocket League®","keyImages":[{"type":"DieselGameBoxTall","url":"https://cdn/rl.jpg"}]}},
		"it2":{"item":{"title":"Fortnite","keyImages":[{"type":"DieselGameBoxTall","url":"https://cdn/fn.jpg"}]}}
	}}`, 0)

	s := testSettings(func(s *config.Settings) {
		s.Epic.Folders = []string{filepath.Join(root, "D", "Epic Games")}
		// Correction faite quand Rocket League était reconnu par son dossier.
		s.Overrides = map[string]config.Override{"dir:" + files.PathKey(rl): {Name: "RL"}}
	})
	list := Scan(s, Env{EpicDataDir: data})
	byID := map[string]game.Game{}
	for _, g := range list {
		byID[g.ID] = g
	}
	if len(list) != 3 {
		t.Fatalf("3 jeux attendus (pas de doublon, pas de DLC) : %+v", list)
	}
	g := byID["epic:Sugar"]
	if g.InstallDir != rl || g.Exe != "" || g.DefaultName != "Rocket League®" || g.Name != "RL" ||
		g.RemoteCover != "https://cdn/rl.jpg" ||
		g.LaunchURL != "com.epicgames.launcher://apps/ns1:it1:Sugar?action=launch&silent=true" {
		t.Errorf("Rocket League doit passer par le nouveau launcher Epic : %+v", g)
	}
	g = byID["epic:Fortnite"]
	if g.InstallDir != moved || g.LaunchURL != "" || !strings.HasSuffix(g.Exe, "FortniteLauncher.exe") ||
		g.Name != "Fortnite" || g.RemoteCover != "https://cdn/fn.jpg" {
		t.Errorf("Fortnite (déplacé, retrouvé par .egstore\\F9.manifest) doit être lancé par son exe : %+v", g)
	}
	if g := byID["dir:"+files.PathKey(unknown)]; g.Name != "Inconnu" {
		t.Errorf("jeu inconnu du launcher : %+v", byID)
	}
}

func TestScanWindows(t *testing.T) {
	root := t.TempDir()
	// Dossier d'un jeu Xbox, sous un dossier aussi configuré en « autres jeux ».
	content := filepath.Join(root, "XboxGames", "Roblox", "Content")
	writeFile(t, filepath.Join(content, "RobloxPlayerBeta.exe"), "", 2*mb)
	writeFile(t, filepath.Join(root, "XboxGames", "Celeste", "Celeste.exe"), "", 2*mb)

	forza := "Microsoft.624F8B84B80_8wekyb3d8bbwe!ForzaHorizon5"
	s := testSettings(func(s *config.Settings) {
		s.Windows.Apps = []string{robloxAppID, forza, "pas un appid"}
		s.Other.Folders = []string{filepath.Join(root, "XboxGames")}
	})
	product := game.StoreProduct{Found: true, Checked: time.Now(), Title: "Roblox - Windows",
		Cover: "https://store-images.s-microsoft.com/image/apps.4.poster?w=600"}
	env := Env{
		PackageDirs: map[string]string{"robloxcorporation.robloxgdk_55nm5eh3cm0pr": content},
		Store: map[string]game.StoreProduct{
			"robloxcorporation.robloxgdk_55nm5eh3cm0pr": product,
			"microsoft.624f8b84b80_8wekyb3d8bbwe":       {Found: false, Checked: time.Now()},
		},
	}
	games := Scan(s, env)
	byID := map[string]game.Game{}
	for _, g := range games {
		byID[g.ID] = g
	}
	rb, ok := byID["windows:"+strings.ToLower(robloxAppID)]
	if !ok {
		t.Fatalf("Roblox absent : %+v", games)
	}
	if rb.Name != "Roblox" || rb.Source != "windows" || rb.Label != "Windows" || rb.AppID != robloxAppID ||
		rb.LaunchURL != `shell:AppsFolder\`+robloxAppID || rb.InstallDir != content || rb.Exe != "" || rb.Direct() {
		t.Errorf("Roblox : %+v", rb)
	}
	if rb.RemoteCover != product.Cover || media.CoverKey(rb) == "" || rb.Store == nil {
		t.Errorf("jaquette du Store : %+v", rb)
	}
	fz := byID["windows:"+strings.ToLower(forza)]
	if fz.Name != "Microsoft.624F8B84B80" || fz.RemoteCover != "" || fz.InstallDir != "" {
		t.Errorf("jeu inconnu du Store et sans dossier : %+v", fz)
	}
	// Le dossier du jeu Windows n'est pas repris comme « autre jeu » ; Celeste, si.
	var others []string
	for _, g := range games {
		if g.Source == "other" {
			others = append(others, g.Name)
		}
	}
	if strings.Join(others, ",") != "Celeste" {
		t.Errorf("autres jeux : %q", others)
	}
	if len(games) != 3 {
		t.Errorf("%d jeux, attendu 3 (l'AppId invalide est ignoré)", len(games))
	}

	// Désactivé : aucun jeu Windows.
	s.Windows.Enabled = false
	for _, g := range Scan(s, env) {
		if g.Source == "windows" {
			t.Fatalf("jeu Windows alors que la section est désactivée : %+v", g)
		}
	}
}

// Dernier lancement : repris de settings.json par le scan.
func TestPlayed(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "Celeste", "Celeste.exe"), "", 2*mb)
	s := testSettings(func(s *config.Settings) { s.Other.Folders = []string{root} })
	games := Scan(s, Env{})
	if len(games) != 1 || games[0].LastPlayed != 0 {
		t.Fatalf("jamais lancé : %+v", games)
	}
	s.Played = map[string]int64{games[0].ID: 1766000000}
	if g := Scan(s, Env{})[0]; g.LastPlayed != 1766000000 {
		t.Fatalf("dernier lancement : %d", g.LastPlayed)
	}

}
