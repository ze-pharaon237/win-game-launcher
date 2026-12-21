// Package library assemble la bibliothèque : les jeux de toutes les sources
// (Steam, Epic, Ubisoft, Battle.net, Windows, dossiers), avec les corrections
// faites à la main.
package library

import (
	"path/filepath"
	"sort"
	"strings"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/sources/epic"
	"gamelauncher/internal/sources/folders"
	"gamelauncher/internal/sources/launchers"
	"gamelauncher/internal/sources/msstore"
	"gamelauncher/internal/sources/steam"
	"gamelauncher/internal/win"
)

// Env contient ce que seul Windows sait fournir (registre, %ProgramData%) :
// rempli par l'appli avec internal/win, et à la main dans les tests.
type Env struct {
	SteamAutoPath string                       // dossier de Steam d'après le registre
	EpicDataDir   string                       // %LOCALAPPDATA%\com.epicgames.eglv2, ou l'ancien %ProgramData%\Epic\EpicGamesLauncher\Data
	Ubisoft       []game.Install               // HKLM\SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs
	BattleNet     []game.Install               // programmes désinstallés par le « Blizzard Uninstaller »
	PackageDirs   map[string]string            // jeux Windows : dossier d'installation par nom de paquet (en minuscules)
	Store         map[string]game.StoreProduct // jeux Windows : fiches du Microsoft Store en cache (details.json)
}

// SteamRoots : dossier de Steam (réglé ou trouvé dans le registre), puis les bibliothèques ajoutées à la main.
func SteamRoots(s config.Settings, env Env) []string {
	root := s.Steam.Path
	if root == "" {
		root = env.SteamAutoPath
	}
	var roots []string
	if root != "" {
		roots = append(roots, root)
	}
	return append(roots, s.Steam.Libraries...)
}

// Scan trouve tous les jeux installés, d'après les réglages s, et leur applique
// les corrections faites à la main. Les jeux sont triés par nom.
func Scan(s config.Settings, env Env) []game.Game {
	var games []game.Game
	if s.Steam.Enabled {
		games = append(games, steam.Scan(SteamRoots(s, env))...)
	}
	if s.Epic.Enabled {
		dataDir := s.Epic.DataDir
		if dataDir == "" {
			dataDir = env.EpicDataDir
		}
		games = append(games, epic.Scan(dataDir, s.Epic.Folders)...)
	}
	var ubiRegistry []game.Install
	if s.Ubisoft.Enabled && s.Ubisoft.Registry {
		ubiRegistry = env.Ubisoft
		games = append(games, launchers.ScanUbisoft(env.Ubisoft)...)
	}
	if s.BattleNet.Enabled && s.BattleNet.Registry {
		games = append(games, launchers.ScanBattleNet(env.BattleNet)...)
	}
	if s.Windows.Enabled {
		// Avant les dossiers : un dossier de jeu Windows (C:\XboxGames\…) n'est pas un « autre jeu ».
		games = append(games, msstore.Scan(s.Windows.Apps, env.PackageDirs, env.Store)...)
	}

	known := map[string]bool{}
	for _, g := range games {
		if g.InstallDir != "" {
			known[files.PathKey(g.InstallDir)] = true
		}
	}
	if s.Ubisoft.Enabled {
		games = append(games, folders.Scan(s.Ubisoft.Folders, "ubisoft", known, ubiRegistry)...)
	}
	if s.BattleNet.Enabled {
		games = append(games, folders.Scan(s.BattleNet.Folders, "battlenet", known, ubiRegistry)...)
	}
	games = append(games, folders.Scan(s.Other.Folders, "other", known, ubiRegistry)...)

	for i := range games {
		games[i].DefaultName = games[i].Name
		if games[i].Source != "other" || games[i].Label == "" {
			games[i].Label = storeLabels[games[i].Source]
		}
		applyOverride(&games[i], overrideFor(s, games[i]))
		games[i].InstalledAt = win.DirCreated(games[i].InstallDir)
		games[i].LastPlayed = s.Played[games[i].ID]
	}
	sort.SliceStable(games, func(i, j int) bool {
		return strings.ToLower(games[i].Name) < strings.ToLower(games[j].Name)
	})

	counts := map[string]int{}
	for _, g := range games {
		counts[g.Source]++
		logging.Debug(g.Source, g.InstallDir, "jeu %q [%s], exe=%q, lancement par boutique=%v, steam=%d, jaquette Epic=%q",
			g.Name, g.Label, g.Exe, !g.Direct(), g.SteamAppID, g.RemoteCover)
	}
	logging.Info("scan", "", "%d jeux : steam=%d epic=%d ubisoft=%d battlenet=%d windows=%d autres=%d",
		len(games), counts["steam"], counts["epic"], counts["ubisoft"], counts["battlenet"], counts["windows"], counts["other"])
	return games
}

var storeLabels = map[string]string{
	"steam": "Steam", "epic": "Epic", "ubisoft": "Ubisoft", "battlenet": "Battle.net", "windows": "Windows", "other": "Autre",
}

// overrideFor renvoie les corrections faites à la main sur le jeu g.
func overrideFor(s config.Settings, g game.Game) config.Override {
	o, ok := s.Overrides[g.ID]
	if !ok && g.Source == "epic" && g.InstallDir != "" {
		// Jeu Epic d'abord reconnu par son dossier, maintenant par son identifiant
		// (données du nouveau launcher Epic) : on garde la correction faite à l'époque.
		o = s.Overrides["dir:"+files.PathKey(g.InstallDir)]
	}
	return o
}

func applyOverride(g *game.Game, o config.Override) {
	if o.Name != "" {
		g.Name = o.Name
	}
	if o.Exe != "" && g.Direct() {
		if p := filepath.Join(g.InstallDir, o.Exe); files.IsFile(p) {
			g.Exe = p
		} else {
			logging.Warn(g.Source, p, "exécutable choisi pour %q introuvable : retour au choix automatique", g.Name)
		}
	}
	g.Hidden = o.Hidden
	g.Favorite = o.Favorite
}
