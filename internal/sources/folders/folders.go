// Package folders trouve les jeux rangés dans des dossiers (chaque sous-dossier
// est un jeu) et choisit l'exécutable à lancer dans le dossier d'un jeu.
package folders

import (
	"os"
	"path/filepath"
	"strings"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
)

// folderLabel : « D:\Games\gOg » -> « gOg ».
func folderLabel(folder string) string {
	if b := filepath.Base(folder); b != "" && b != "." && b != string(filepath.Separator) && !strings.HasSuffix(b, ":") {
		return b
	}
	return folder // racine d'un disque : « D:\ »
}

// Noms de dossiers qui regroupent plusieurs jeux (Ubisoft Game Launcher\games, ...).
var containerNames = map[string]bool{"games": true, "jeux": true, "game library": true}

// isContainer : le dossier regroupe des jeux au lieu d'en être un. On reste
// prudent : un jeu sans exe à sa racine (Far Cry 6\bin\FarCry6.exe) reste un jeu.
func isContainer(dir string, known map[string]bool) bool {
	if containerNames[strings.ToLower(filepath.Base(dir))] {
		return true
	}
	prefix := files.PathKey(dir) + string(filepath.Separator)
	for k := range known {
		if strings.HasPrefix(k, prefix) {
			return true // contient un jeu déjà trouvé : D:\SteamLibrary, ...
		}
	}
	// Des sous-dossiers marqués par une boutique sont des jeux.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() || SkipDir(e.Name()) {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		if files.IsFile(filepath.Join(sub, ".build.info")) || files.IsDir(filepath.Join(sub, ".egstore")) {
			return true
		}
	}
	return false
}

// Scan parcourt des dossiers de jeux. Chaque sous-dossier est un jeu,
// sauf les launchers (ignorés) et les dossiers qui regroupent des jeux
// (parcourus à leur tour, jusqu'à 3 niveaux).
func Scan(folders []string, source string, known map[string]bool, ubiRegistry []game.Install) []game.Game {
	ubiByName := map[string]game.Install{}
	for _, in := range ubiRegistry {
		ubiByName[strings.ToLower(filepath.Base(in.Dir))] = in
	}

	var games []game.Game
	label := "" // nom du dossier configuré en cours, étiquette des jeux "other"
	var visit func(dir string, depth int)
	visit = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			logging.Warn(source, dir, "dossier illisible : %v", err)
			return
		}
		for _, e := range entries {
			if !e.IsDir() || SkipDir(e.Name()) {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			key := files.PathKey(sub)
			if known[key] {
				continue
			}
			if l := launcherOf(sub); l != "" {
				logging.Info(source, sub, "launcher %s ignoré", l)
				continue
			}
			if depth < 3 && isContainer(sub, known) {
				logging.Debug(source, sub, "dossier qui regroupe des jeux : parcouru")
				visit(sub, depth+1)
				continue
			}
			if g, ok := GameFromDir(sub, "", source, ubiByName); ok {
				known[key] = true
				g.Label = label
				games = append(games, g)
			}
		}
	}

	for _, folder := range folders {
		if !files.IsDir(folder) {
			logging.Warn(source, folder, "dossier introuvable")
			continue
		}
		label = folderLabel(folder)
		if l := launcherOf(folder); l != "" {
			// Ubisoft range ses jeux dans un sous-dossier « games » de son launcher.
			if g := filepath.Join(folder, "games"); files.IsDir(g) {
				logging.Info(source, folder, "dossier du launcher %s : seul son sous-dossier games est parcouru", l)
				visit(g, 1)
			} else {
				logging.Warn(source, folder, "dossier du launcher %s : il ne contient pas de jeux", l)
			}
			continue
		}
		visit(folder, 0)
	}
	return games
}

// GameFromDir crée le jeu d'un dossier. name vide = nom déduit du dossier.
// Un fichier .build.info indique un jeu Battle.net, quel que soit le dossier configuré.
func GameFromDir(dir, name, source string, ubiByName map[string]game.Install) (game.Game, bool) {
	if name == "" {
		name = game.NameFromFolder(filepath.Base(dir))
	}
	if files.IsFile(filepath.Join(dir, ".build.info")) {
		source = "battlenet"
	}
	if source != "battlenet" {
		if in, ok := ubiByName[strings.ToLower(filepath.Base(dir))]; ok {
			// Jeu Ubisoft déplacé : Ubisoft Connect ne le connaît plus ici, on garde
			// son nom mais on le lance directement.
			source = "ubisoft"
			if in.Name != "" {
				name = in.Name
			}
		}
	}
	cands := FindExeCandidates(dir, name, source == "battlenet")
	if len(cands) == 0 {
		logging.Warn(source, dir, "%s : aucun exécutable de jeu trouvé", name)
		return game.Game{}, false
	}
	return game.Game{
		ID:         "dir:" + files.PathKey(dir),
		Name:       name,
		Source:     source,
		InstallDir: dir,
		Exe:        filepath.Join(dir, cands[0].Rel),
	}, true
}
