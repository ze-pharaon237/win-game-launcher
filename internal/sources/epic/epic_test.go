package epic

import (
	"encoding/base64"
	"path/filepath"
	"testing"

	"gamelauncher/internal/game"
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
	m, ok := epicInstallationGame(a, map[string]game.EpicCatalogItem{"it1": {Title: "Rocket League®"}})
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

func TestEpicManifest(t *testing.T) {
	data := []byte(`{
		"FormatVersion": 0,
		"bIsIncompleteInstall": false,
		"DisplayName": "Alan Wake 2",
		"InstallLocation": "C:\\Program Files\\Epic Games\\AlanWake2",
		"LaunchExecutable": "AlanWake2.exe",
		"AppCategories": ["public", "games", "applications"],
		"AppName": "Dill",
		"MainGameAppName": "Dill",
		"CatalogNamespace": "dc9d2e595d0e4650b35d659f90d41059",
		"CatalogItemId": "4d0aaeb5e7134f739ee8f2bcab4d6ab2"
	}`)
	m, ok, err := parseEpicManifest(data)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	got := epicLaunchURL(m.CatalogNamespace, m.CatalogItemID, m.AppName, false)
	want := "com.epicgames.launcher://apps/dc9d2e595d0e4650b35d659f90d41059%3A4d0aaeb5e7134f739ee8f2bcab4d6ab2%3ADill?action=launch&silent=true"
	if got != want {
		t.Fatalf("got %s", got)
	}
}

func TestEpicManifestSkipped(t *testing.T) {
	cases := map[string]string{
		"DLC":        `{"DisplayName":"Extension","AppName":"dlc1","MainGameAppName":"game"}`,
		"incomplet":  `{"DisplayName":"Jeu","AppName":"g","bIsIncompleteInstall":true}`,
		"pas un jeu": `{"DisplayName":"Unreal Engine","AppName":"UE_5.4","AppCategories":["engines"]}`,
	}
	for name, text := range cases {
		if _, ok, err := parseEpicManifest([]byte(text)); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v, ce manifeste aurait dû être ignoré", name, ok, err)
		}
	}
}

func TestEpicCatalog(t *testing.T) {
	jsonText := `[
		{"id":"aaa","title":"Jeu A","keyImages":[
			{"type":"Thumbnail","url":"https://img/thumb.jpg"},
			{"type":"DieselGameBoxTall","url":"https://img/tall.jpg"}]},
		{"id":"bbb","keyImages":[{"type":"DieselGameBox","url":"https://img/wide.jpg"}]},
		{"id":"ccc","keyImages":[]}
	]`
	data := []byte(base64.StdEncoding.EncodeToString([]byte(jsonText)) + "\r\n")
	got := parseEpicCatalog(data)
	if got["aaa"].Cover != "https://img/tall.jpg" || got["aaa"].Title != "Jeu A" ||
		got["bbb"].Cover != "https://img/wide.jpg" || got["ccc"].Cover != "" {
		t.Fatalf("got %v", got)
	}
}

func TestEpicCatalogDetails(t *testing.T) {
	data := []byte(`{"items":{"it1":{"item":{"title":"Rocket League®","description":"Du foot en voiture.","developer":"Psyonix",
		"keyImages":[{"type":"DieselGameBoxTall","url":"https://cdn/tall.jpg"},{"type":"DieselGameBox","url":"https://cdn/wide.jpg"},
		{"type":"DieselGameBoxLogo","url":"https://cdn/logo.png"}]}},
		"it2":{"item":{"title":"Même titre","description":"Même titre"}}}}`)
	got := parseEpicCatalogCache(data)
	if e := got["it1"]; e.Hero != "https://cdn/wide.jpg" || e.Logo != "https://cdn/logo.png" ||
		e.Description != "Du foot en voiture." || e.Developer != "Psyonix" || e.Cover != "https://cdn/tall.jpg" {
		t.Fatalf("%+v", e)
	}
	if got["it2"].Description != "" {
		t.Fatalf("une description qui répète le titre doit être ignorée : %+v", got["it2"])
	}
}

func TestWatchTarget(t *testing.T) {
	root := t.TempDir()
	newDir := filepath.Join(root, "com.epicgames.eglv2")
	writeFile(t, filepath.Join(newDir, "installations.jsonl"), `{"version":1}`, 0)
	legacy := filepath.Join(root, "Data")
	writeFile(t, filepath.Join(legacy, "Manifests", "a.item"), "{}", 0)

	dir, match, ok := WatchTarget(newDir)
	if !ok || dir != newDir || !match("Installations.jsonl") || match("cache") {
		t.Errorf("nouveau launcher : %q %v", dir, ok)
	}
	dir, match, ok = WatchTarget(legacy)
	if !ok || dir != filepath.Join(legacy, "Manifests") || !match("ABC.item") || match("ABC.item.tmp") {
		t.Errorf("ancien launcher : %q %v", dir, ok)
	}
	if _, _, ok := WatchTarget(filepath.Join(root, "absent")); ok {
		t.Error("dossier absent : rien à surveiller")
	}
}
