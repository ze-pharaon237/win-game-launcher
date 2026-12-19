package app

import (
	"time"

	"gamelauncher/internal/game"
	"gamelauncher/internal/library"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/media"
	"gamelauncher/internal/sources/epic"
	"gamelauncher/internal/sources/msstore"
	"gamelauncher/internal/win"
)

// detectEnv lit ce qui dépend de Windows : l'emplacement de Steam dans le
// registre, le dossier de données du launcher Epic, les jeux qu'Ubisoft Connect
// et Battle.net déclarent dans le registre.
func detectEnv() library.Env {
	return library.Env{
		SteamAutoPath: win.SteamPath(),
		EpicDataDir:   win.EpicDataDir(epic.IsDataDir),
		Ubisoft:       installs(win.UbisoftInstalls()),
		BattleNet:     installs(win.BattleNetInstalls()),
	}
}

func installs(list []win.Install) []game.Install {
	out := make([]game.Install, len(list))
	for i, in := range list {
		out[i] = game.Install(in)
	}
	return out
}

// startScan lance une recherche des jeux en arrière-plan. Le résultat arrive
// dans window.onScanDone côté interface, avec les jaquettes déjà en cache ;
// les autres arrivent ensuite une à une dans window.onCover.
func (a *app) startScan() {
	a.mu.Lock()
	if a.scanning {
		a.rescan = true
		a.mu.Unlock()
		return
	}
	a.scanning = true
	s := a.settings
	a.mu.Unlock()

	go func() {
		start := time.Now()
		env := detectEnv()
		if s.Windows.Enabled {
			env.PackageDirs = msstore.PackageDirs(s.Windows.Apps, win.PackageDir)
		}
		env.Store = a.details.StoreSnapshot()
		list := library.Scan(s, env)
		var todo []game.Game
		if s.Covers.SteamSearch {
			todo = media.ApplyCachedCovers(list, a.covers, time.Now())
		}
		cached := 0
		for i := range list {
			if key := media.CoverKey(list[i]); key != "" && a.images.Has(key) {
				list[i].Cover = a.images.URL(key)
				cached++
			}
		}
		if list == nil {
			list = []game.Game{}
		}
		logging.Info("scan", "", "scan terminé en %s, %d jaquettes déjà en cache", time.Since(start).Round(time.Millisecond), cached)

		byID := make(map[string]game.Game, len(list))
		for _, g := range list {
			byID[g.ID] = g
		}
		a.mu.Lock()
		a.games, a.scanning = byID, false
		again := a.rescan
		a.rescan = false
		a.mu.Unlock()

		a.eval("onScanDone", list)
		a.updateTrayTip()
		if again {
			a.startScan()
			return
		}
		steamRoot := s.Steam.Path
		if steamRoot == "" {
			steamRoot = env.SteamAutoPath
		}
		a.coverPass(list, todo, steamRoot)
	}()
}
