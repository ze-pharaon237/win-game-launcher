package main

import (
	"encoding/base64"
	"sort"
	"strings"
	"testing"
)

func TestLibraryFoldersCurrentFormat(t *testing.T) {
	text := `"libraryfolders"
{
	"0"
	{
		"path"		"C:\\Program Files (x86)\\Steam"
		"label"		""
		"apps"
		{
			"228980"		"123"
		}
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
		"apps"	{ }
	}
}`
	got, err := parseLibraryFolders(text)
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(got)
	want := []string{`C:\Program Files (x86)\Steam`, `D:\SteamLibrary`}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestLibraryFoldersOldFormat(t *testing.T) {
	text := `"LibraryFolders"
{
	"TimeNextStatsReport"		"1600000000"
	"ContentStatsID"		"-123"
	"1"		"E:\\Games\\Steam"
}`
	got, err := parseLibraryFolders(text)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != `E:\Games\Steam` {
		t.Fatalf("got %q", got)
	}
}

func TestAppManifest(t *testing.T) {
	text := "\ufeff" + `"AppState"
{
	"appid"		"570"
	"Universe"		"1"
	"name"		"Dota \"2\""
	"StateFlags"		"4"
	"installdir"		"dota 2 beta"
	// commentaire
}`
	m, ok, err := parseAppManifest(text)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if m.AppID != "570" || m.Name != `Dota "2"` || m.InstallDir != "dota 2 beta" {
		t.Fatalf("got %+v", m)
	}
	g := steamGame(m, `D:\x`)
	if g.LaunchURL != "steam://rungameid/570" || g.SteamAppID != 570 {
		t.Fatalf("got %+v", g)
	}
}

func TestAppManifestSkipped(t *testing.T) {
	cases := map[string]string{
		"redistributables":  `"AppState" { "appid" "228980" "name" "Steamworks Common Redistributables" "StateFlags" "4" }`,
		"proton":            `"AppState" { "appid" "1493710" "name" "Proton Experimental" "StateFlags" "4" }`,
		"en téléchargement": `"AppState" { "appid" "10" "name" "Counter-Strike" "StateFlags" "1026" }`,
	}
	for name, text := range cases {
		if _, ok, err := parseAppManifest(text); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v, ce manifeste aurait dû être ignoré", name, ok, err)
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
