package media

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gamelauncher/internal/game"
)

func TestBestSteamMatch(t *testing.T) {
	items := []steamSearchItem{
		{4435490, "Call of Duty®: Modern Warfare® 4", "app"},
		{1938090, "Call of Duty®", "app"},
	}
	if it, tier, ok := bestSteamMatch([]string{"Call of Duty"}, items); !ok || it.ID != 1938090 || tier != 0 {
		t.Errorf("Call of Duty : %v %d %v", it, tier, ok)
	}
	if _, _, ok := bestSteamMatch([]string{"Call of"}, items); ok {
		t.Error("un nom partiel ne doit pas être accepté")
	}
}

// Les cas réels signalés, avec les réponses du Steam Store.
func TestMatchTier(t *testing.T) {
	cases := []struct {
		name, steam string
		want        int
	}{
		{"Bus Simulator 27", "Bus Simulator 27", 0},
		{"skate.", "skate.", 0},
		{"Forza Horizon 6", "Forza Horizon 6", 0},
		{"Far Cry 6", "Far Cry® 6", 0},
		{"Age of Empires IV", "Age of Empires IV: Anniversary Edition", 1},
		{"Horizon Forbidden West", "Horizon Forbidden West™ Complete Edition", 1},
		{"Horizon Forbiden West", "Horizon Forbidden West™ Complete Edition", 2},
		{"Taxi Life - A City Friving Simulator", "Taxi Life: A City Driving Simulator", 2},
		// À refuser
		{"Alan Wake 2", "Alan Wake", -1},
		{"Age of Empires IV", "Age of Empires IV: Raiders of the North", -1},
		{"Bus Simulator 27", "Bus Simulator 27: Deluxe Pack", -1},
		{"Forza Horizon 6", "Forza Horizon 5", -1},
		{"Forza Horizon 6", "Forza Horizon 6 Premium Upgrade", -1},
		{"Inside", "Insider", -1},
		{"Horizon Forbiden West", "Horizon Zero Dawn™ Complete Edition", -1},
	}
	for _, c := range cases {
		if got := matchTier(c.name, c.steam); got != c.want {
			t.Errorf("matchTier(%q, %q) = %d, attendu %d", c.name, c.steam, got, c.want)
		}
	}
}

func TestCoverQueries(t *testing.T) {
	got := coverQueries(game.Game{Name: "Taxi Life - A City Friving Simulator"})
	if len(got) > coverMaxQueries || got[0] != "Taxi Life - A City Friving Simulator" || got[1] != "Taxi Life" {
		t.Errorf("got %q", got)
	}
	got = coverQueries(game.Game{Name: "Horizon Forbiden West"})
	if strings.Join(got, "|") != "Horizon Forbiden West|Horizon Forbiden|Horizon" {
		t.Errorf("got %q", got)
	}
}

// Recherche de jaquettes contre un faux Steam Store.
func TestLookupCover(t *testing.T) {
	var terms []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		term := r.URL.Query().Get("term")
		terms = append(terms, term)
		items := []steamSearchItem{}
		if term == "Rocket League" {
			items = append(items, steamSearchItem{252950, "Rocket League®", "app"})
		}
		json.NewEncoder(w).Encode(map[string]any{"items": items})
	}))
	defer srv.Close()
	old, oldPause := steamSearchURL, coverQueryPause
	steamSearchURL, coverQueryPause = srv.URL, 0
	defer func() { steamSearchURL, coverQueryPause = old, oldPause }()

	cache := LoadCoverCache(filepath.Join(t.TempDir(), "covers.json"))
	g := game.Game{ID: "dir:x", Name: "rocketleague", Source: "epic", Exe: `D:\Games\rocketleague\Binaries\Win64\RocketLeague.exe`}
	if filepath.Separator == '/' {
		g.Exe = "/games/rocketleague/Binaries/Win64/RocketLeague.exe"
	}
	id, err := LookupCover(http.DefaultClient, cache, g)
	if err != nil || id != 252950 {
		t.Fatalf("id=%d err=%v recherches=%v", id, err, terms)
	}

	// Le cache évite de redemander, et se relit depuis le disque.
	reloaded := LoadCoverCache(cache.path)
	games := []game.Game{g, {ID: "dir:y", Name: "Inconnu", Source: "other"}, {ID: "steam:1", Name: "S", Source: "steam", SteamAppID: 1}}
	todo := ApplyCachedCovers(games, reloaded, time.Now())
	if games[0].SteamAppID != 252950 || len(todo) != 1 || todo[0].ID != "dir:y" {
		t.Fatalf("appid=%d todo=%+v", games[0].SteamAppID, todo)
	}
	// Un jeu introuvable n'est pas redemandé avant 7 jours.
	if _, err := LookupCover(http.DefaultClient, reloaded, todo[0]); err != nil {
		t.Fatal(err)
	}
	if todo := ApplyCachedCovers([]game.Game{{ID: "dir:y", Name: "Inconnu"}}, reloaded, time.Now()); len(todo) != 0 {
		t.Errorf("introuvable récent redemandé : %+v", todo)
	}
	if todo := ApplyCachedCovers([]game.Game{{ID: "dir:y", Name: "Inconnu"}}, reloaded, time.Now().Add(CoverRetryAfter+time.Hour)); len(todo) != 1 {
		t.Errorf("introuvable ancien non redemandé")
	}
}

func TestRateLimitAndCacheVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	old := steamSearchURL
	steamSearchURL = srv.URL
	defer func() { steamSearchURL = old }()
	if _, err := steamSearch(http.DefaultClient, "x"); err != ErrRateLimited {
		t.Fatalf("err = %v", err)
	}

	// Un cache de l'ancienne version oublie ses « introuvables », garde ses trouvailles.
	path := filepath.Join(t.TempDir(), "covers.json")
	writeFile(t, path, `{"entries":{"skate":{"appId":0,"checked":"2026-12-18T10:00:00Z"},"hades":{"appId":1145360,"checked":"2026-12-18T10:00:00Z"}}}`, 0)
	c := LoadCoverCache(path)
	if _, ok := c.Get("skate."); ok {
		t.Error("ancien introuvable gardé")
	}
	if e, ok := c.Get("Hades"); !ok || e.AppID != 1145360 {
		t.Error("ancienne trouvaille perdue")
	}
}
