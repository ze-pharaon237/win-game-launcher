// Package steam trouve les jeux Steam installés : bibliothèques déclarées dans
// libraryfolders.vdf, et un appmanifest_<id>.acf par jeu.
package steam

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
)

// Outils Steam qui ne sont pas des jeux.
var steamIgnoredApps = map[string]bool{
	"228980": true, // Steamworks Common Redistributables
}

var steamIgnoredPrefixes = []string{"Steamworks", "Proton ", "Steam Linux Runtime"}

// parseLibraryFolders renvoie les dossiers de bibliothèque déclarés dans libraryfolders.vdf.
// Gère le format actuel ("0" { "path" "..." }) et l'ancien ("1" "D:\\SteamLibrary").
func parseLibraryFolders(text string) ([]string, error) {
	root, err := parseVDF(text)
	if err != nil {
		return nil, err
	}
	lf := root.obj("libraryfolders")
	if lf == nil {
		return nil, fmt.Errorf("libraryfolders.vdf: section libraryfolders absente")
	}
	var paths []string
	for key, v := range lf {
		if _, err := strconv.Atoi(key); err != nil {
			continue // TimeNextStatsReport, ContentStatsID...
		}
		switch val := v.(type) {
		case string:
			paths = append(paths, val)
		case vdfNode:
			if p := val.str("path"); p != "" {
				paths = append(paths, p)
			}
		}
	}
	return paths, nil
}

type steamManifest struct {
	AppID      string
	Name       string
	InstallDir string
}

// parseAppManifest lit un appmanifest_<id>.acf. ok vaut false pour ce qui
// n'est pas un jeu jouable (outil, installation pas terminée).
func parseAppManifest(text string) (m steamManifest, ok bool, err error) {
	root, err := parseVDF(text)
	if err != nil {
		return m, false, err
	}
	st := root.obj("appstate")
	if st == nil {
		return m, false, fmt.Errorf("appmanifest: section AppState absente")
	}
	m = steamManifest{
		AppID:      st.str("appid"),
		Name:       st.str("name"),
		InstallDir: st.str("installdir"),
	}
	if m.AppID == "" || m.Name == "" {
		return m, false, nil
	}
	if steamIgnoredApps[m.AppID] {
		return m, false, nil
	}
	for _, p := range steamIgnoredPrefixes {
		if strings.HasPrefix(m.Name, p) {
			return m, false, nil
		}
	}
	// StateFlags : le bit 4 signifie « entièrement installé ».
	if f := st.str("stateflags"); f != "" {
		if n, err := strconv.Atoi(f); err == nil && n&4 == 0 {
			return m, false, nil
		}
	}
	return m, true, nil
}

func steamGame(m steamManifest, installDir string) game.Game {
	appID, _ := strconv.Atoi(m.AppID)
	return game.Game{
		ID:         "steam:" + m.AppID,
		Name:       m.Name,
		Source:     "steam",
		SteamAppID: appID,
		InstallDir: installDir,
		LaunchURL:  "steam://rungameid/" + m.AppID,
	}
}

// steamLibraryRoot accepte « D:\SteamLibrary » comme « D:\SteamLibrary\steamapps ».
func steamLibraryRoot(p string) string {
	if strings.EqualFold(filepath.Base(p), "steamapps") {
		return filepath.Dir(p)
	}
	return p
}

// Scan lit les jeux de chaque bibliothèque. roots contient le dossier de
// Steam puis les bibliothèques ajoutées à la main. Les autres bibliothèques
// sont trouvées dans steamapps\libraryfolders.vdf, qui n'existe que dans le
// dossier de Steam.
func Scan(roots []string) []game.Game {
	libraries := findLibraries(roots, true)
	seenApp := map[string]bool{}
	var games []game.Game
	for _, lib := range libraries {
		steamapps := filepath.Join(lib, "steamapps")
		for _, f := range files.List(steamapps, "appmanifest_", ".acf") {
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			m, ok, err := parseAppManifest(string(data))
			if err != nil {
				logging.Warn("steam", f, "manifeste illisible : %v", err)
				continue
			}
			if !ok || seenApp[m.AppID] {
				continue
			}
			seenApp[m.AppID] = true
			games = append(games, steamGame(m, filepath.Join(steamapps, "common", m.InstallDir)))
		}
	}
	logging.Info("steam", "", "%d jeux Steam trouvés dans %d bibliothèques", len(games), len(libraries))
	return games
}

// Libraries renvoie les bibliothèques Steam (dossiers qui contiennent steamapps), sans doublon :
// celles de roots et celles que libraryfolders.vdf déclare. Sans rien noter dans le journal.
func Libraries(roots []string) []string { return findLibraries(roots, false) }

func findLibraries(roots []string, warn bool) []string {
	var found []string
	for _, r := range roots {
		r = steamLibraryRoot(r)
		if !files.IsDir(filepath.Join(r, "steamapps")) {
			if warn {
				logging.Warn("steam", r, "pas de dossier steamapps ici")
			}
			continue
		}
		found = append(found, r)
		if data, err := os.ReadFile(filepath.Join(r, "steamapps", "libraryfolders.vdf")); err == nil {
			if paths, err := parseLibraryFolders(string(data)); err == nil {
				found = append(found, paths...)
			} else if warn {
				logging.Warn("steam", r, "libraryfolders.vdf illisible : %v", err)
			}
		}
	}
	var libraries []string
	seen := map[string]bool{}
	for _, lib := range found {
		if !seen[files.PathKey(lib)] {
			seen[files.PathKey(lib)] = true
			libraries = append(libraries, lib)
		}
	}
	return libraries
}

// WatchedFile : fichiers de steamapps dont un changement peut ajouter ou retirer un jeu
// (manifestes des jeux, liste des bibliothèques).
func WatchedFile(name string) bool {
	n := strings.ToLower(name)
	return n == "libraryfolders.vdf" || strings.HasPrefix(n, "appmanifest_") && strings.HasSuffix(n, ".acf")
}
