package folders

import (
	"path/filepath"
	"strings"
	"testing"
)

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
		got := FindExeCandidates(dir, c.name, false)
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
	if c := FindExeCandidates(dir, "Comic Jumper", false); len(c) != 1 {
		t.Errorf("Comic Jumper : %v", c)
	}
}
