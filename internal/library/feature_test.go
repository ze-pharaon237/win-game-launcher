package library

import (
	"path/filepath"
	"strings"
	"testing"

	"gamelauncher/internal/config"
	"gamelauncher/internal/game"
	"gamelauncher/internal/sources/folders"
)

// Exe à 4 niveaux de profondeur (cas WorldWarZ), dans un jeu Epic sans .mancpn.
func TestDeepExe(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Epic Games")
	wwz := filepath.Join(root, "Games", "WorldWarZ")
	writeFile(t, filepath.Join(wwz, ".egstore", "x.manifest"), "", 0)
	writeFile(t, filepath.Join(wwz, "Binaries", "Win64", "Retail", "Bin", "wwzRetailEgs.exe"), "", 120*mb)
	writeFile(t, filepath.Join(wwz, "Binaries", "Win64", "Retail", "Bin", "CrashSender.exe"), "", 2*mb)

	games := Scan(testSettings(func(s *config.Settings) { s.Epic.Folders = []string{root} }), Env{})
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

	games := Scan(testSettings(func(s *config.Settings) { s.Other.Folders = []string{root} }), Env{})
	got := map[string]string{}
	for _, g := range games {
		got[g.Name] = filepath.ToSlash(strings.TrimPrefix(g.Exe, g.InstallDir))
	}
	want := map[string]string{"ELDEN RING": "/Game/start_protected_game.exe", "Far Cry 6": "/bin/FarCry6.exe"}
	if len(got) != 2 || got["ELDEN RING"] != want["ELDEN RING"] || got["Far Cry 6"] != want["Far Cry 6"] {
		t.Fatalf("got %v, attendu %v", got, want)
	}
	for _, c := range folders.FindExeCandidates(er, "ELDEN RING", false) {
		if strings.Contains(c.Rel, "Artbook") || strings.Contains(c.Rel, "Guide") {
			t.Errorf("contenu bonus proposé comme exe : %s", c.Rel)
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
	env := Env{Ubisoft: []game.Install{{ID: "7", Name: "Assassin's Creed", Dir: ubiReg}}}

	s := testSettings(func(s *config.Settings) {
		s.Steam.Path = steam
		s.BattleNet.Folders = []string{bnet}
	})
	sources := func(games []game.Game) string {
		var out []string
		for _, g := range games {
			out = append(out, g.Source+":"+g.Name)
		}
		return strings.Join(out, ",")
	}

	games := Scan(s, env)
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
	if got := sources(Scan(s, env)); got != "" {
		t.Fatalf("tout désactivé : %s", got)
	}
}

// L'étiquette d'un jeu « autre » est le nom du dossier configuré, casse comprise.
func TestOtherLabel(t *testing.T) {
	root := t.TempDir()
	gog := filepath.Join(root, "games", "gOg")
	writeFile(t, filepath.Join(gog, "Celeste", "Celeste.exe"), "", 5*mb)
	writeFile(t, filepath.Join(gog, "Diablo", ".build.info"), "", 0)
	writeFile(t, filepath.Join(gog, "Diablo", "Diablo Launcher.exe"), "", 5*mb)
	games := Scan(testSettings(func(s *config.Settings) { s.Other.Folders = []string{gog} }), Env{})
	labels := map[string]string{}
	for _, g := range games {
		labels[g.Name] = g.Label
	}
	if labels["Celeste"] != "gOg" || labels["Diablo"] != "Battle.net" {
		t.Fatalf("got %v", labels)
	}
}
