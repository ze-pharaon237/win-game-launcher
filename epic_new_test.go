package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// Lignes de installations.jsonl telles que les écrit le nouveau launcher Epic :
// en-tête, puis complete:false et complete:true pour chaque installation.
func TestEpicInstallations(t *testing.T) {
	data := "\ufeff" + `{"version":1,"entries":0}
{"installationId":"A1","complete":false,"dir":"D:\\Games\\Epic Games\\Games\\rocketleague","platform":"Windows","namespace":"ns1","itemId":"it1","artifactId":"Sugar","tags":[],"pendingVersion":"2.1","launchCommand":"","launchExecutable":"Binaries\\Win64\\RocketLeague.exe","writtenAt":"2026-11-02T10:00:00Z"}
{"installationId":"A1","complete":true,"dir":"D:\\Games\\Epic Games\\Games\\rocketleague","namespace":"ns1","itemId":"it1","artifactId":"Sugar","version":"2.1","launchExecutable":"Binaries\\Win64\\RocketLeague.exe"}
pas du json
{"installationId":"B2","parentInstallationId":"A1","complete":true,"dir":"D:\\x","namespace":"ns1","itemId":"dlc","artifactId":"SugarDLC"}

{"installationId":"A1","complete":false,"pendingVersion":"2.2"}
`
	list, bad := parseEpicInstallations([]byte(data))
	if bad != 1 || len(list) != 2 {
		t.Fatalf("bad=%d list=%+v", bad, list)
	}
	a := list[0]
	if a.InstallationID != "A1" || a.Complete || !a.everComplete || a.ArtifactID != "Sugar" ||
		a.Dir != `D:\Games\Epic Games\Games\rocketleague` || a.LaunchExecutable != `Binaries\Win64\RocketLeague.exe` {
		t.Fatalf("A1 : %+v", a)
	}
	// Mise à jour en cours : toujours un jeu installé. Le titre vient du catalogue.
	m, ok := epicInstallationGame(a, map[string]epicCatalogItem{"it1": {Title: "Rocket League®"}})
	if !ok || m.AppName != "Sugar" || m.DisplayName != "Rocket League®" || m.InstallationGUID != "A1" {
		t.Fatalf("A1 converti : ok=%v %+v", ok, m)
	}
	if _, ok := epicInstallationGame(list[1], nil); ok {
		t.Fatalf("un DLC (parentInstallationId) doit être ignoré")
	}
}

// Une installation jamais terminée ne compte que si son exe est là.
func TestEpicInstallationNeverComplete(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Game")
	in := epicInstallation{InstallationID: "X", ArtifactID: "App", Dir: dir, LaunchExecutable: "game.exe"}
	if _, ok := epicInstallationGame(in, nil); ok {
		t.Fatal("installation pas terminée sans exe : doit être ignorée")
	}
	writeFile(t, filepath.Join(dir, "game.exe"), "", mb)
	m, ok := epicInstallationGame(in, nil)
	if !ok || m.DisplayName != "Game" {
		t.Fatalf("installation avec exe : ok=%v %+v", ok, m)
	}
}

func TestEpicCatalogCache(t *testing.T) {
	data := []byte(`{"version":3,"items":{
		"it1":{"item":{"id":"it1","title":"Rocket League®","keyImages":[
			{"type":"DieselGameBox","url":"https://cdn/wide.jpg","md5":"aa"},
			{"type":"DieselGameBoxTall","url":"https://cdn/tall.jpg","md5":"bb"}]},"fetchedAt":"2026-12-01"},
		"it2":{"title":"Sans enveloppe","keyImages":[{"type":"Thumbnail","url":"https://cdn/t.jpg"}]},
		"it3":{"item":{"title":"Sans image"}}
	}}`)
	got := parseEpicCatalogCache(data)
	if got["it1"].Title != "Rocket League®" || got["it1"].Cover != "https://cdn/tall.jpg" ||
		got["it2"].Title != "Sans enveloppe" || got["it2"].Cover != "https://cdn/t.jpg" ||
		got["it3"].Title != "Sans image" || got["it3"].Cover != "" {
		t.Fatalf("got %+v", got)
	}
	if parseEpicCatalogCache([]byte(`[1,2]`)) != nil {
		t.Fatal("format inconnu : nil attendu")
	}
}

func TestEpicDataFormat(t *testing.T) {
	root := t.TempDir()
	newDir := filepath.Join(root, "com.epicgames.eglv2")
	writeFile(t, filepath.Join(newDir, "installations.jsonl"), `{"version":1}`, 0)
	other := filepath.Join(root, "AutreNom")
	writeFile(t, filepath.Join(other, "last-version.txt"), "0.115.0", 0)
	legacy := filepath.Join(root, "Data")
	writeFile(t, filepath.Join(legacy, "Manifests", "a.item"), "{}", 0)
	empty := filepath.Join(root, "Vide")
	writeFile(t, filepath.Join(empty, "x.txt"), "", 0)

	for dir, want := range map[string]string{
		newDir: epicFormatNew, other: epicFormatNew, legacy: epicFormatLegacy,
		empty: epicFormatNone, filepath.Join(root, "absent"): epicFormatNone, "": epicFormatNone,
	} {
		if got := epicDataFormat(dir); got != want {
			t.Errorf("%s : %q, attendu %q", dir, got, want)
		}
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

	s := testSettings(func(s *Settings) {
		s.Epic.Folders = []string{filepath.Join(root, "D", "Epic Games")}
		// Correction faite quand Rocket League était reconnu par son dossier.
		s.Overrides = map[string]Override{"dir:" + pathKey(rl): {Name: "RL"}}
	})
	list := scanAll(s, scanEnv{EpicDataDir: data})
	byID := map[string]Game{}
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
	if g := byID["dir:"+pathKey(unknown)]; g.Name != "Inconnu" {
		t.Errorf("jeu inconnu du launcher : %+v", byID)
	}
}
