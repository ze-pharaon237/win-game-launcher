package app

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/game"
	"gamelauncher/internal/library"
	"gamelauncher/internal/testutil"
)

func TestScanScheduler(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	at := func(d time.Duration) time.Time { return t0.Add(d) }
	var s scanScheduler
	if !s.due().IsZero() || s.take(t0) {
		t.Fatal("aucun changement : pas de scan")
	}

	// Un changement : scan 20 s plus tard.
	if d := s.changed(at(0)); !d.Equal(at(quietDelay)) {
		t.Fatalf("scan prévu à %v", d.Sub(t0))
	}
	// Un autre 10 s après : le scan recule.
	if d := s.changed(at(10 * time.Second)); !d.Equal(at(30 * time.Second)) {
		t.Fatalf("scan prévu à %v", d.Sub(t0))
	}
	if s.take(at(29 * time.Second)) {
		t.Fatal("trop tôt")
	}
	if !s.take(at(30 * time.Second)) {
		t.Fatal("scan attendu à 30 s")
	}
	if s.take(at(31 * time.Second)) {
		t.Fatal("changements déjà vus")
	}

	// Changement juste après : pas plus d'un scan par minute.
	if d := s.changed(at(35 * time.Second)); !d.Equal(at(90 * time.Second)) {
		t.Fatalf("scan prévu à %v, attendu 1 min 30 s", d.Sub(t0))
	}
	s.take(at(90 * time.Second))

	// Changements sans fin (téléchargement Steam) : scan au plus tard 3 min après le premier.
	start := 10 * time.Minute
	var d time.Time
	for i := time.Duration(0); i < 10*time.Minute; i += 5 * time.Second {
		d = s.changed(at(start + i))
		if s.take(at(start + i)) {
			break
		}
	}
	if !d.Equal(at(start + maxDelay)) {
		t.Fatalf("scan prévu à %v, attendu %v", d.Sub(t0), start+maxDelay)
	}
}

func TestPendingDirs(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	root := filepath.Join(string(filepath.Separator), "jeux")
	p := pendingDirs{}
	p.add(filepath.Join(root, "Celeste"), now)
	p.add(filepath.Join(root, "Pack"), now)
	p.add(filepath.Join(root, "Disparu"), now)
	p.add(filepath.Join(root, "celeste"), now.Add(time.Hour)) // même dossier (casse ignorée) : date gardée

	exists := func(dir string) bool { return !strings.HasSuffix(dir, "disparu") }
	games := []game.Game{{InstallDir: filepath.Join(root, "Pack", "Jeu 1")}} // Pack regroupe des jeux

	if d := p.afterScan(games, now.Add(time.Minute), exists); d != time.Minute {
		t.Errorf("délai %v, attendu 1 min", d)
	}
	if len(p) != 1 {
		t.Fatalf("seul Celeste doit rester : %v", p)
	}
	if d := p.afterScan(nil, now.Add(10*time.Minute), exists); d != 3*time.Minute {
		t.Errorf("délai %v, attendu 3 min", d)
	}
	if d := p.afterScan(nil, now.Add(time.Hour), exists); d != 10*time.Minute {
		t.Errorf("délai %v, attendu 10 min", d)
	}
	games = []game.Game{{InstallDir: filepath.Join(root, "Celeste")}}
	if d := p.afterScan(games, now.Add(time.Hour), exists); d != 0 || len(p) != 0 {
		t.Errorf("Celeste trouvé : plus rien n'attend (%v, %v)", d, p)
	}
	p.add(filepath.Join(root, "Lent"), now)
	if d := p.afterScan(nil, now.Add(pendingFor+time.Minute), exists); d != 0 || len(p) != 0 {
		t.Errorf("trop long : abandonné (%v, %v)", d, p)
	}
}

func TestWatchTargets(t *testing.T) {
	root := t.TempDir()
	steamDir := filepath.Join(root, "Steam")
	lib2 := filepath.Join(root, "SteamLibrary")
	testutil.WriteFile(t, filepath.Join(steamDir, "steamapps", "libraryfolders.vdf"), `"libraryfolders" {
		"0" { "path" "`+strings.ReplaceAll(steamDir, `\`, `\\`)+`" }
		"1" { "path" "`+strings.ReplaceAll(lib2, `\`, `\\`)+`" }
	}`, 0)
	testutil.WriteFile(t, filepath.Join(lib2, "steamapps", "appmanifest_1.acf"), "", 0)
	epicData := filepath.Join(root, "com.epicgames.eglv2")
	testutil.WriteFile(t, filepath.Join(epicData, "installations.jsonl"), "{}", 0)
	others := filepath.Join(root, "Jeux")
	testutil.WriteFile(t, filepath.Join(others, "x.txt"), "", 0)

	s := config.Defaults()
	s.Steam.Path = steamDir
	s.Other.Folders = []string{others, filepath.Join(root, "absent")}
	s.Epic.Folders = []string{others}                  // même dossier : surveillé une fois
	s.Windows.Apps = []string{"A.B_1234567890abc!App"} // jeux Windows : pas surveillés
	env := library.Env{EpicDataDir: epicData}

	var got []string
	for _, w := range watchTargets(s, env) {
		got = append(got, w.Kind+" "+strings.TrimPrefix(w.Dir, root))
	}
	sort.Strings(got)
	sep := string(filepath.Separator)
	want := []string{
		"battlenet ", "dir " + sep + "Jeux",
		"files " + sep + "Steam" + sep + "steamapps", "files " + sep + "SteamLibrary" + sep + "steamapps",
		"files " + sep + "com.epicgames.eglv2", "ubisoft ",
	}
	sort.Strings(want)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("surveillances :\n%v\nattendu :\n%v", got, want)
	}

	s.System.WatchGames = false
	if w := watchTargets(s, env); len(w) != 0 {
		t.Errorf("détection désactivée : %v", w)
	}
}
