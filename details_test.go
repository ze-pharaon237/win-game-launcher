package main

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
)

func TestPlainText(t *testing.T) {
	got := plainText("Un jeu &quot;culte&quot;<br>\r\n  de <b>FromSoftware</b> &amp; Bandai.")
	if got != `Un jeu "culte" de FromSoftware & Bandai.` {
		t.Fatalf("%q", got)
	}
}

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
	img := testJPEG(t)
	_, hits := fakeSteamDetails(t, img)
	dir := t.TempDir()
	cs := newCoverStore(filepath.Join(dir, "covers"), http.DefaultClient)
	cache := loadDetailsCache(filepath.Join(dir, "details.json"))
	src := detailsSource{client: http.DefaultClient, images: cs, cache: cache}

	g := Game{ID: "dir:elden", Name: "ELDEN RING", SteamAppID: 1245620}
	d := src.loadDetails(g)
	if d.Source != "steam" || d.Description != `Levez-vous, "Sans-éclat".` || d.Released != "24 févr. 2022" ||
		strings.Join(d.Genres, ",") != "Action,RPG" || d.Developers[0] != "FromSoftware Inc." || d.Publishers[0] != "Bandai Namco" {
		t.Fatalf("textes : %+v", d)
	}
	if d.Hero != "hero-steam-1245620" || d.Logo != "logo-steam-1245620" || !cs.has(d.Hero) || !cs.has(d.Logo) {
		t.Fatalf("images : %+v", d)
	}

	// Deuxième ouverture : tout vient du cache, aucun appel réseau.
	n := len(*hits)
	again := loadDetailsCache(filepath.Join(dir, "details.json")) // relu depuis le disque
	src.cache = again
	if d2 := src.loadDetails(g); d2.Description != d.Description || d2.Hero != d.Hero || len(*hits) != n {
		t.Fatalf("deuxième ouverture : %+v, appels %v", d2, (*hits)[n:])
	}

	// Jeu inconnu de Steam : mémorisé, pas redemandé avant 3 jours.
	unknown := Game{ID: "x", Name: "Inconnu", SteamAppID: 42}
	if d := src.loadDetails(unknown); d.Description != "" || d.Hero != "" {
		t.Fatalf("jeu inconnu : %+v", d)
	}
	n = len(*hits)
	src.loadDetails(unknown)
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
	img := testJPEG(t)
	srv, hits := fakeSteamDetails(t, img)
	dir := t.TempDir()
	cs := newCoverStore(filepath.Join(dir, "covers"), http.DefaultClient)
	searched := false
	src := detailsSource{client: http.DefaultClient, images: cs, cache: loadDetailsCache(""),
		findSteam: func(Game) int { searched = true; return 0 }}

	g := Game{ID: "epic:Sugar", Name: "Rocket League", RemoteCover: srv.URL + "/epic/cover.jpg",
		Epic: &epicCatalogItem{Description: "Du foot en voiture.", Developer: "Psyonix", Hero: srv.URL + "/epic/hero.jpg"}}
	d := src.loadDetails(g)
	if d.Source != "epic" || d.Description != "Du foot en voiture." || d.Developers[0] != "Psyonix" ||
		d.Hero != "hero-"+coverKey(g) || d.Logo != "" || searched {
		t.Fatalf("%+v searched=%v hits=%v", d, searched, *hits)
	}
}

func TestEpicCatalogDetails(t *testing.T) {
	data := []byte(`{"items":{"it1":{"item":{"title":"Rocket League®","description":"Du foot en voiture.","developer":"Psyonix",
		"keyImages":[{"type":"DieselGameBoxTall","url":"https://cdn/tall.jpg"},{"type":"DieselGameBox","url":"https://cdn/wide.jpg"},
		{"type":"DieselGameBoxLogo","url":"https://cdn/logo.png"}]}},
		"it2":{"item":{"title":"Même titre","description":"Même titre"}}}}`)
	got := parseEpicCatalogCache(data)
	if e := got["it1"]; e.Hero != "https://cdn/wide.jpg" || e.Logo != "https://cdn/logo.png" ||
		e.Description != "Du foot en voiture." || e.Developer != "Psyonix" || e.Cover != "https://cdn/tall.jpg" {
		t.Fatalf("%+v", e)
	}
	if got["it2"].Description != "" {
		t.Fatalf("une description qui répète le titre doit être ignorée : %+v", got["it2"])
	}
}

// Les images de fiche suivent la jaquette de leur jeu lors du nettoyage du cache.
func TestPruneKeepsDetailImages(t *testing.T) {
	dir := t.TempDir()
	cs := newCoverStore(dir, http.DefaultClient)
	for _, k := range []string{"steam-1", "hero-steam-1", "logo-steam-1", "steam-2", "hero-steam-2"} {
		if err := cs.save(k, []byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	cs.prune(map[string]bool{"steam-1": true})
	var left []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if strings.Join(left, ",") != "hero-steam-1.jpg,logo-steam-1.jpg,steam-1.jpg" {
		t.Fatalf("%v", left)
	}
}

func TestDirSize(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.bin"), "", 3*mb)
	writeFile(t, filepath.Join(dir, "sous", "b.bin"), "", mb)
	if got := dirSize(dir); got != 4*mb {
		t.Fatalf("%d", got)
	}
}
