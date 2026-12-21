package app

import (
	"bytes"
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

// startScan lance une recherche des jeux en arrière-plan, demandée par la page ou après un
// changement de réglages. Le résultat arrive dans window.onScanDone côté interface, avec les
// jaquettes déjà en cache ; les autres arrivent ensuite une à une dans window.onCover.
func (a *app) startScan() { a.scan(false) }

// startAutoScan : scan lancé par la surveillance des dossiers (watch_windows.go). Si la liste
// n'a pas changé, la page n'en sait rien.
func (a *app) startAutoScan() { a.scan(true) }

func (a *app) scan(auto bool) {
	a.mu.Lock()
	if a.scanning {
		a.rescan = true
		a.rescanManual = a.rescanManual || !auto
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
		if list == nil {
			list = []game.Game{}
		}
		changed := a.saveGamesCache(list)
		cached := a.setCoverURLs(list)
		how := "scan"
		if auto {
			how = "scan automatique"
		}
		logging.Info("scan", "", "%s terminé en %s, %d jaquettes déjà en cache", how, time.Since(start).Round(time.Millisecond), cached)

		byID := make(map[string]game.Game, len(list))
		for _, g := range list {
			byID[g.ID] = g
		}
		a.mu.Lock()
		a.games, a.scanning = byID, false
		again, againAuto := a.rescan, !a.rescanManual
		a.rescan, a.rescanManual = false, false
		a.mu.Unlock()

		a.updateWatches(s, env)
		a.watchAfterScan(list)
		if !auto || changed {
			a.eval("onScanDone", list)
			a.updateTrayTip()
		} else {
			logging.Debug("scan", "", "rien de changé")
		}
		if again {
			a.scan(againAuto)
			return
		}
		if auto && !changed {
			return
		}
		steamRoot := s.Steam.Path
		if steamRoot == "" {
			steamRoot = env.SteamAutoPath
		}
		a.coverPass(list, todo, steamRoot)
	}()
}

// setCoverURLs donne aux jeux l'adresse de leur jaquette si elle est déjà en cache. Renvoie
// leur nombre.
func (a *app) setCoverURLs(list []game.Game) int {
	n := 0
	for i := range list {
		if key := media.CoverKey(list[i]); key != "" && a.images.Has(key) {
			list[i].Cover = a.images.URL(key)
			n++
		}
	}
	return n
}

// Liste du dernier scan (games.json, library.LoadCache) : affichée dès l'ouverture de la page
// (goCachedGames), avant la fin du premier scan.

// loadGamesCache lit games.json au démarrage. Les jeux sont aussi utilisables (lancement,
// fiche) avant la fin du premier scan.
func (a *app) loadGamesCache() {
	a.mu.Lock()
	s := a.settings
	a.mu.Unlock()
	list, err := library.LoadCache(a.gamesPath, s)
	if err != nil {
		logging.Warn("scan", a.gamesPath, "liste du dernier scan ignorée : %v", err)
		return
	}
	if len(list) == 0 {
		return
	}
	a.setCoverURLs(list)
	byID := make(map[string]game.Game, len(list))
	for _, g := range list {
		byID[g.ID] = g
	}
	a.mu.Lock()
	a.games, a.cachedList = byID, list
	a.mu.Unlock()
	logging.Info("scan", a.gamesPath, "%d jeux du dernier scan affichés en attendant le nouveau", len(list))
}

// cachedGames : la liste de games.json, pour la page (goCachedGames). Vide après le premier scan.
func (a *app) cachedGames() []game.Game {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cachedList == nil {
		return []game.Game{}
	}
	return a.cachedList
}

// saveGamesCache écrit games.json si la liste a changé depuis le dernier scan, et le dit.
func (a *app) saveGamesCache(list []game.Game) bool {
	data, err := library.EncodeCache(list)
	if err != nil {
		logging.Warn("scan", a.gamesPath, "liste des jeux non enregistrée : %v", err)
		return true
	}
	a.mu.Lock()
	same := bytes.Equal(data, a.lastCache)
	a.lastCache, a.cachedList = data, nil
	a.mu.Unlock()
	if same {
		return false
	}
	if err := library.SaveCache(a.gamesPath, data); err != nil {
		logging.Warn("scan", a.gamesPath, "liste des jeux non enregistrée : %v", err)
	}
	return true
}
