// Package launchers trouve les jeux qu'Ubisoft Connect et Battle.net déclarent
// dans le registre (lu par internal/win).
package launchers

import (
	"path/filepath"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/sources/folders"
)

func ScanUbisoft(installs []game.Install) []game.Game {
	var games []game.Game
	for _, in := range installs {
		if !files.IsDir(in.Dir) {
			logging.Warn("ubisoft", in.Dir, "jeu %s déclaré dans le registre, mais dossier introuvable (déplacé ?)", in.ID)
			continue
		}
		name := in.Name
		if name == "" {
			name = game.NameFromFolder(filepath.Base(in.Dir))
		}
		games = append(games, game.Game{
			ID:         "ubisoft:" + in.ID,
			Name:       name,
			Source:     "ubisoft",
			InstallDir: in.Dir,
			LaunchURL:  "uplay://launch/" + in.ID + "/0",
		})
	}
	return games
}

func ScanBattleNet(installs []game.Install) []game.Game {
	var games []game.Game
	for _, in := range installs {
		if !files.IsDir(in.Dir) {
			logging.Warn("battlenet", in.Dir, "%s déclaré dans le registre, mais dossier introuvable (déplacé ?)", in.Name)
			continue
		}
		if g, ok := folders.GameFromDir(in.Dir, in.Name, "battlenet", nil); ok {
			games = append(games, g)
		}
	}
	return games
}
