package media

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gamelauncher/internal/game"
)

// Faux Steam pour la fiche : textes (appdetails), adresses des images (GetItems), images.
func fakeSteamDetails(t *testing.T, img []byte) (*httptest.Server, *[]string) {
	var mu sync.Mutex
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		switch {
		case r.URL.Path == "/appdetails" && r.URL.Query().Get("appids") == "1245620":
			if r.URL.Query().Get("l") != "french" {
				t.Errorf("la fiche doit être demandée en français : %s", r.URL.RawQuery)
			}
			w.Write([]byte(`{"1245620":{"success":true,"data":{
				"short_description":"Levez-vous, &quot;Sans-éclat&quot;.",
				"developers":["FromSoftware Inc."],"publishers":["Bandai Namco"],
				"genres":[{"id":"1","description":"Action"},{"id":"3","description":"RPG"}],
				"release_date":{"coming_soon":false,"date":"24 févr. 2022"}}}}`))
		case r.URL.Path == "/appdetails":
			w.Write([]byte(`{"` + r.URL.Query().Get("appids") + `":{"success":false}}`))
		case r.URL.Path == "/items":
			json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{"store_items": []any{
				map[string]any{"appid": 1245620, "assets": map[string]string{
					"asset_url_format": "steam/apps/1245620/${FILENAME}?t=1",
					"library_hero":     "abc/library_hero.jpg",
				}},
			}}})
		case strings.HasSuffix(r.URL.Path, "/library_hero.jpg") && strings.HasPrefix(r.URL.Path, "/assets/"),
			r.URL.Path == "/legacy/1245620/logo.png",
			r.URL.Path == "/epic/hero.jpg":
			w.Write(img)
		default:
			http.NotFound(w, r)
		}
	}))
	old := []string{steamItemsURL, steamAssetBase, steamLegacyCDN, steamAppDetailsURL}
	steamItemsURL, steamAssetBase, steamLegacyCDN, steamAppDetailsURL =
		srv.URL+"/items", srv.URL+"/assets/", srv.URL+"/legacy/", srv.URL+"/appdetails"
	t.Cleanup(func() {
		steamItemsURL, steamAssetBase, steamLegacyCDN, steamAppDetailsURL = old[0], old[1], old[2], old[3]
		srv.Close()
	})
	return srv, &hits
}

func TestLoadDetailsSteam(t *testing.T) {
	img := jpegImage(t)
	_, hits := fakeSteamDetails(t, img)
	dir := t.TempDir()
	cs := NewCoverStore(filepath.Join(dir, "covers"), http.DefaultClient)
	cache := LoadDetailsCache(filepath.Join(dir, "details.json"))
	src := DetailsSource{Client: http.DefaultClient, Images: cs, Cache: cache}

	g := game.Game{ID: "dir:elden", Name: "ELDEN RING", SteamAppID: 1245620}
	d := src.Load(g)
	if d.Source != "steam" || d.Description != `Levez-vous, "Sans-éclat".` || d.Released != "24 févr. 2022" ||
		strings.Join(d.Genres, ",") != "Action,RPG" || d.Developers[0] != "FromSoftware Inc." || d.Publishers[0] != "Bandai Namco" {
		t.Fatalf("textes : %+v", d)
	}
	if d.Hero != "hero-steam-1245620" || d.Logo != "logo-steam-1245620" || !cs.Has(d.Hero) || !cs.Has(d.Logo) {
		t.Fatalf("images : %+v", d)
	}

	// Deuxième ouverture : tout vient du cache, aucun appel réseau.
	n := len(*hits)
	again := LoadDetailsCache(filepath.Join(dir, "details.json")) // relu depuis le disque
	src.Cache = again
	if d2 := src.Load(g); d2.Description != d.Description || d2.Hero != d.Hero || len(*hits) != n {
		t.Fatalf("deuxième ouverture : %+v, appels %v", d2, (*hits)[n:])
	}

	// Jeu inconnu de Steam : mémorisé, pas redemandé avant 3 jours.
	unknown := game.Game{ID: "x", Name: "Inconnu", SteamAppID: 42}
	if d := src.Load(unknown); d.Description != "" || d.Hero != "" {
		t.Fatalf("jeu inconnu : %+v", d)
	}
	n = len(*hits)
	src.Load(unknown)
	if len(*hits) != n {
		t.Fatalf("jeu inconnu redemandé : %v", (*hits)[n:])
	}
	if _, stale := again.get(42, time.Now().Add(detailsRetryAfter+time.Hour)); !stale {
		t.Fatal("après 3 jours, le jeu inconnu doit être redemandé")
	}
}

// Jeu Epic : textes et fond du catalogue Epic, logo absent ; pas de recherche Steam
// puisque la description et le fond sont là.
func TestLoadDetailsEpic(t *testing.T) {
	img := jpegImage(t)
	srv, hits := fakeSteamDetails(t, img)
	dir := t.TempDir()
	cs := NewCoverStore(filepath.Join(dir, "covers"), http.DefaultClient)
	searched := false
	src := DetailsSource{Client: http.DefaultClient, Images: cs, Cache: LoadDetailsCache(""),
		FindSteam: func(game.Game) int { searched = true; return 0 }}

	g := game.Game{ID: "epic:Sugar", Name: "Rocket League", RemoteCover: srv.URL + "/epic/cover.jpg",
		Epic: &game.EpicCatalogItem{Description: "Du foot en voiture.", Developer: "Psyonix", Hero: srv.URL + "/epic/hero.jpg"}}
	d := src.Load(g)
	if d.Source != "epic" || d.Description != "Du foot en voiture." || d.Developers[0] != "Psyonix" ||
		d.Hero != "hero-"+CoverKey(g) || d.Logo != "" || searched {
		t.Fatalf("%+v searched=%v hits=%v", d, searched, *hits)
	}
}

// Les images de fiche suivent la jaquette de leur jeu lors du nettoyage du cache.
func TestPruneKeepsDetailImages(t *testing.T) {
	dir := t.TempDir()
	cs := NewCoverStore(dir, http.DefaultClient)
	for _, k := range []string{"steam-1", "hero-steam-1", "logo-steam-1", "steam-2", "hero-steam-2"} {
		if err := cs.save(k, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	cs.Prune(map[string]bool{"steam-1": true})
	var left []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if strings.Join(left, ",") != "hero-steam-1.jpg,logo-steam-1.jpg,steam-1.jpg" {
		t.Fatalf("%v", left)
	}
}
