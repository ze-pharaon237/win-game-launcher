package app

import (
	"path/filepath"
	"strings"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/library"
	"gamelauncher/internal/sources/epic"
	"gamelauncher/internal/sources/steam"
)

// Nouveaux jeux détectés tout seuls : ce qu'il faut surveiller, et quand relancer un scan.
// La surveillance elle-même (Windows) est dans watch_windows.go.
//
//   - dossiers de jeux configurés (autres jeux, dossiers Epic, Ubisoft, Battle.net) : seulement
//     leur premier niveau. Un nouveau jeu = un nouveau dossier ; une sauvegarde écrite dans le
//     dossier d'un jeu ne relance rien ;
//   - Steam : appmanifest_*.acf et libraryfolders.vdf dans steamapps de chaque bibliothèque ;
//   - Epic : installations.jsonl (nouveau launcher) ou Manifests\*.item (ancien) ;
//   - Ubisoft Connect, Battle.net : leurs clés du registre.
//
// Les jeux Windows (Microsoft Store) ne sont pas surveillés : ils sont ajoutés à la main par leur AppId.

// Sortes de surveillance.
const (
	watchGameDir   = "dir"       // dossier dont chaque sous-dossier est un jeu
	watchFiles     = "files"     // fichiers d'un launcher dans un dossier (Match)
	watchUbisoft   = "ubisoft"   // registre
	watchBattleNet = "battlenet" // registre
)

type watchTarget struct {
	Kind  string
	Dir   string                 // watchGameDir, watchFiles
	Match func(name string) bool // watchFiles : fichiers dont un changement compte
}

func (t watchTarget) key() string { return t.Kind + "\x00" + files.PathKey(t.Dir) }

// watchTargets : tout ce qu'il faut surveiller d'après les réglages s et ce que Windows a dit
// au dernier scan (env). Rien si la détection est désactivée.
func watchTargets(s config.Settings, env library.Env) []watchTarget {
	if !s.System.WatchGames {
		return nil
	}
	var out []watchTarget
	seen := map[string]bool{}
	add := func(t watchTarget) {
		if t.Kind == watchGameDir || t.Kind == watchFiles {
			if t.Dir == "" || !files.IsDir(t.Dir) {
				return
			}
		}
		if !seen[t.key()] {
			seen[t.key()] = true
			out = append(out, t)
		}
	}
	gameDirs := func(list []string) {
		for _, d := range list {
			add(watchTarget{Kind: watchGameDir, Dir: d})
		}
	}
	if s.Steam.Enabled {
		for _, lib := range steam.Libraries(library.SteamRoots(s, env)) {
			add(watchTarget{Kind: watchFiles, Dir: filepath.Join(lib, "steamapps"), Match: steam.WatchedFile})
		}
	}
	if s.Epic.Enabled {
		data := s.Epic.DataDir
		if data == "" {
			data = env.EpicDataDir
		}
		if dir, match, ok := epic.WatchTarget(data); ok {
			add(watchTarget{Kind: watchFiles, Dir: dir, Match: match})
		}
		gameDirs(s.Epic.Folders)
	}
	if s.Ubisoft.Enabled {
		if s.Ubisoft.Registry {
			add(watchTarget{Kind: watchUbisoft})
		}
		gameDirs(s.Ubisoft.Folders)
	}
	if s.BattleNet.Enabled {
		if s.BattleNet.Registry {
			add(watchTarget{Kind: watchBattleNet})
		}
		gameDirs(s.BattleNet.Folders)
	}
	gameDirs(s.Other.Folders)
	return out
}

// Regroupement des changements : un téléchargement Steam réécrit souvent son appmanifest, une
// copie de jeu crée des dossiers à la suite. Le scan part quietDelay après le dernier changement,
// au plus tard maxDelay après le premier (changements sans fin), et jamais moins de minScanGap
// après le scan automatique précédent.
const (
	quietDelay = 20 * time.Second
	maxDelay   = 3 * time.Minute
	minScanGap = time.Minute
)

// scanScheduler décide quand lancer le scan automatique. Pas de verrou : à protéger par l'appelant.
type scanScheduler struct {
	first, last time.Time // premier et dernier changement pas encore vus par un scan ; first zéro : aucun
	lastScan    time.Time
}

// changed note un changement et renvoie l'heure du scan.
func (s *scanScheduler) changed(now time.Time) time.Time {
	if s.first.IsZero() {
		s.first = now
	}
	s.last = now
	return s.due()
}

// due : heure du scan, zéro si aucun changement n'attend.
func (s *scanScheduler) due() time.Time {
	if s.first.IsZero() {
		return time.Time{}
	}
	t := s.last.Add(quietDelay)
	if limit := s.first.Add(maxDelay); limit.Before(t) {
		t = limit
	}
	if gap := s.lastScan.Add(minScanGap); t.Before(gap) {
		t = gap
	}
	return t
}

// take : true s'il est l'heure de scanner ; les changements sont alors considérés comme vus.
func (s *scanScheduler) take(now time.Time) bool {
	d := s.due()
	if d.IsZero() || now.Before(d) {
		return false
	}
	s.first, s.last, s.lastScan = time.Time{}, time.Time{}, now
	return true
}

// Un jeu copié ou décompressé dans un dossier surveillé : son dossier apparaît tout de suite,
// son exe parfois bien plus tard. Le dossier reste « en attente » et le scan est refait de temps
// en temps, jusqu'à ce qu'il donne un jeu (ou disparaisse), pendant pendingFor au plus (gros jeu
// décompressé lentement, sur un disque lent).
const pendingFor = 6 * time.Hour

type pendingDirs map[string]time.Time // chemin (files.PathKey) -> apparition

func (p pendingDirs) add(dir string, now time.Time) {
	if _, ok := p[files.PathKey(dir)]; !ok {
		p[files.PathKey(dir)] = now
	}
}

// afterScan retire les dossiers devenus des jeux (ou qui en contiennent), disparus ou attendus
// depuis trop longtemps. Renvoie le délai avant de refaire un scan, 0 si plus rien n'attend.
func (p pendingDirs) afterScan(games []game.Game, now time.Time, exists func(string) bool) time.Duration {
	if len(p) == 0 {
		return 0
	}
	installed := make([]string, 0, len(games))
	for _, g := range games {
		if g.InstallDir != "" {
			installed = append(installed, files.PathKey(g.InstallDir))
		}
	}
	var oldest time.Time
	for dir, since := range p {
		found := false
		for _, k := range installed {
			if k == dir || strings.HasPrefix(k, dir+string(filepath.Separator)) {
				found = true
				break
			}
		}
		if found || !exists(dir) || now.Sub(since) > pendingFor {
			delete(p, dir)
			continue
		}
		if oldest.IsZero() || since.Before(oldest) {
			oldest = since
		}
	}
	if len(p) == 0 {
		return 0
	}
	// D'abord souvent (petit jeu, copie rapide), puis de moins en moins.
	switch age := now.Sub(oldest); {
	case age < 5*time.Minute:
		return time.Minute
	case age < 30*time.Minute:
		return 3 * time.Minute
	default:
		return 10 * time.Minute
	}
}
