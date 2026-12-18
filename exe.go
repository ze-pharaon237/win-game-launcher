package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// Trouver le bon .exe dans le dossier d'un jeu : on liste les .exe niveau par
// niveau (jusqu'à 6), on écarte les installeurs, outils et contenus bonus, puis
// on note chaque candidat. L'utilisateur peut toujours corriger le choix à la main.

const (
	exeMaxDepth = 6
	// Une fois un exe plausible trouvé, on ne descend que de 2 niveaux de plus :
	// inutile de parcourir tout un jeu de 100 Go.
	exeExtraDepth = 2
	exeMaxDirs    = 5000
)

// Mots qui désignent un contenu bonus (artbook, bande-son, guide...) et pas le
// jeu, dans un nom de dossier ou d'exe : ce sont des catégories, pas des jeux.
var extrasWords = map[string]bool{
	"artbook": true, "soundtrack": true, "ost": true, "guide": true, "manual": true,
	"wallpaper": true, "wallpapers": true, "bonus": true, "extras": true, "goodies": true,
	"comic": true, "comics": true, "making": true, "digitalbook": true,
}

// words découpe un nom en mots : "ERD_ArtbookOST" -> erd, artbook, ost.
func words(s string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}
	rs := []rune(s)
	for i, r := range rs {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && unicode.IsLower(rs[i-1]) {
			flush() // "ArtbookOST" : coupure entre k et O
		}
		cur = append(cur, r)
	}
	flush()
	return out
}

func isExtras(name string) bool {
	for _, w := range words(name) {
		if extrasWords[w] {
			return true
		}
	}
	return false
}

// Dossiers qui ne contiennent jamais l'exécutable principal d'un jeu.
var skippedDirs = map[string]bool{
	"_commonredist": true, "commonredist": true, "redist": true, "redistributables": true,
	"directx": true, "directxredist": true, "dxsetup": true, "vcredist": true, "dotnet": true,
	"prerequisites": true, "prereqs": true, "_prereqs": true, "installer": true, "__installer": true,
	"_installer": true, "support": true, "easyanticheat": true, "battleye": true,
	"engine":        true, // Unreal : Engine\Binaries ne contient que des outils
	"crashreporter": true, "blizzardbrowser": true, "$recycle.bin": true, "system volume information": true,
}

func skipDir(name string) bool {
	if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "$") {
		return true
	}
	return skippedDirs[strings.ToLower(name)]
}

// Exécutables des launchers eux-mêmes : un dossier qui en contient un à sa
// racine est un launcher, pas un jeu.
var launcherExes = map[string]string{
	"steam.exe":                   "Steam",
	"epicgameslauncher.exe":       "Epic Games",
	"battle.net.exe":              "Battle.net",
	"battle.net launcher.exe":     "Battle.net",
	"upc.exe":                     "Ubisoft Connect",
	"ubisoftconnect.exe":          "Ubisoft Connect",
	"ubisoftgamelauncher.exe":     "Ubisoft Connect",
	"ubisoftgamelauncher64.exe":   "Ubisoft Connect",
	"uplaywebcore.exe":            "Ubisoft Connect",
	"galaxyclient.exe":            "GOG Galaxy",
	"eadesktop.exe":               "EA app",
	"origin.exe":                  "Origin",
	"rockstarservice.exe":         "Rockstar Games Launcher",
	"launcherpatcher.exe":         "Rockstar Games Launcher",
	"amazon games ui.exe":         "Amazon Games",
	"playnite.desktopapp.exe":     "Playnite",
	"playnite.fullscreenapp.exe":  "Playnite",
	"ubisoftconnectinstaller.exe": "Ubisoft Connect",
}

// launcherOf renvoie le nom du launcher installé dans dir, ou "".
func launcherOf(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if l := launcherExes[strings.ToLower(e.Name())]; l != "" && !e.IsDir() {
			return l
		}
	}
	return ""
}

// .exe qui ne sont jamais le jeu (sauf si leur nom est celui du jeu : « Crash Bandicoot »).
var exeExcluded = []string{
	"unins", "setup", "install", "redist", "dxwebsetup", "directx", "vc_", "crash", "bugreport",
	"report", "prereq", "easyanticheat", "eac_launcher", "battleye", "beservice", "launcherbe",
	"dotnet", "physx", "oalinst", "updater", "cleanup", "touchup", "uploader", "cefprocess",
	"webhelper", "subprocess", "bootstrap", "browser", "errorreporter",
}

// .exe qui peuvent être le jeu, mais le sont rarement.
var exePenalized = []string{"launcher", "config", "settings", "editor", "server", "tool", "helper", "benchmark", "_be"}

type exeCandidate struct {
	Rel   string `json:"rel"` // chemin relatif au dossier du jeu
	Size  int64  `json:"size"`
	Score int    `json:"score"`
}

// nameMatch mesure la ressemblance entre le nom d'un exe (sans extension) et celui du jeu.
func nameMatch(base, gameName string) int {
	nb, ng, acr := alnum(base), alnum(gameName), acronym(gameName)
	switch {
	case nb == "" || ng == "":
		return 0
	case nb == ng:
		return 100
	case len(ng) >= 3 && strings.Contains(nb, ng), len(nb) >= 3 && strings.Contains(ng, nb):
		return 60
	case len(acr) >= 2 && strings.HasPrefix(nb, acr):
		return 50
	}
	return 0
}

func excludedExe(base, gameName string) bool {
	if launcherExes[base+".exe"] != "" {
		return true
	}
	if isExtras(base) {
		return nameMatch(base, gameName) < 100 // « Comic Jumper.exe » pour le jeu Comic Jumper
	}
	for _, w := range exeExcluded {
		if strings.Contains(base, w) {
			return nameMatch(base, gameName) < 60
		}
	}
	return false
}

// alnum garde uniquement lettres et chiffres en minuscules : "The Witcher 3" -> "thewitcher3".
func alnum(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// acronym : "Grand Theft Auto V" -> "gtav", pour reconnaître GTAV.exe.
func acronym(s string) string {
	var b strings.Builder
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		r := []rune(strings.ToLower(w))
		if unicode.IsDigit(r[0]) {
			b.WriteString(string(r)) // garde les numéros entiers : "2077"
		} else {
			b.WriteRune(r[0])
		}
	}
	return b.String()
}

// scoreExe note un candidat. blizzard : les jeux Battle.net se lancent par
// « <Jeu> Launcher.exe » à la racine, qui passe par Battle.net.
func scoreExe(gameName, rel string, size int64, blizzard bool) int {
	base := strings.ToLower(strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel)))
	depth := strings.Count(filepath.ToSlash(rel), "/")

	score := nameMatch(base, gameName)
	score -= 15 * depth // un exe à la racine est plus probable
	switch mb := size >> 20; {
	case mb >= 50:
		score += 30
	case mb >= 10:
		score += 20
	case mb >= 2:
		score += 10
	}
	if blizzard && depth == 0 && strings.HasSuffix(base, " launcher") {
		return score + 100
	}
	// Nom standard du lanceur d'EasyAntiCheat : le jeu doit démarrer par lui.
	if base == "start_protected_game" {
		return score + 150
	}
	for _, w := range exePenalized {
		if strings.Contains(base, w) {
			score -= 40
			break
		}
	}
	return score
}

// findExeCandidates renvoie les .exe plausibles du dossier, le meilleur en premier.
// Parcours en largeur : les niveaux proches de la racine sont lus d'abord.
func findExeCandidates(dir, gameName string, blizzard bool) []exeCandidate {
	type level struct {
		rel   string
		depth int
	}
	var out []exeCandidate
	queue := []level{{"", 0}}
	stopDepth := exeMaxDepth
	visited := 0
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur.depth > stopDepth {
			break // le parcours en largeur garantit que la suite est encore plus profonde
		}
		if visited++; visited > exeMaxDirs {
			logDebug("exe", dir, "recherche d'exe arrêtée après %d dossiers", exeMaxDirs)
			break
		}
		entries, err := os.ReadDir(filepath.Join(dir, cur.rel))
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			rel := filepath.Join(cur.rel, name)
			if e.IsDir() {
				if cur.depth < exeMaxDepth && !skipDir(name) && !isExtras(name) {
					queue = append(queue, level{rel, cur.depth + 1})
				}
				continue
			}
			if !strings.EqualFold(filepath.Ext(name), ".exe") {
				continue
			}
			base := strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
			if excludedExe(base, gameName) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			out = append(out, exeCandidate{Rel: rel, Size: info.Size(), Score: scoreExe(gameName, rel, info.Size(), blizzard)})
			plausible := nameMatch(base, gameName) >= 50 || info.Size() >= 10<<20
			if plausible && stopDepth == exeMaxDepth {
				stopDepth = min(cur.depth+exeExtraDepth, exeMaxDepth)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Size > out[j].Size
	})
	return out
}

// hasRootExe indique si dir contient directement un .exe.
func hasRootExe(dir string) bool {
	return len(listFiles(dir, "", ".exe")) > 0
}

// listFiles remplace filepath.Glob, qui prend les « [ ] » des noms de dossiers
// pour des motifs.
func listFiles(dir, prefix, suffix string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		if !e.IsDir() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, suffix) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// trimBOM retire l'en-tête UTF-8 que certains outils Windows ajoutent aux
// fichiers JSON, et que encoding/json refuse.
func trimBOM(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	return data
}
