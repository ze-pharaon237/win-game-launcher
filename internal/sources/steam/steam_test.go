package steam

import (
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
