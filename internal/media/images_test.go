package media

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"gamelauncher/internal/game"
)

// Faux Steam : l'API donne des adresses avec identifiant ; seules elles
// existent pour le jeu récent (3354750), l'ancien (1466860) n'a que l'adresse classique.
func fakeSteam(t *testing.T, img []byte) (*httptest.Server, *[]string) {
	var mu sync.Mutex
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path)
		mu.Unlock()
		switch {
		case r.URL.Path == "/items":
			json.NewEncoder(w).Encode(map[string]any{"response": map[string]any{"store_items": []any{
				map[string]any{"appid": 3354750, "assets": map[string]string{
					"asset_url_format": "steam/apps/3354750/${FILENAME}?t=1",
					"library_capsule":  "abc/library_capsule.jpg",
				}},
			}}})
		case r.URL.Path == "/assets/steam/apps/3354750/abc/library_capsule.jpg",
			r.URL.Path == "/legacy/1466860/library_600x900.jpg",
			r.URL.Path == "/epic/cover.jpg":
			w.Write(img)
		case r.URL.Path == "/epic/notimage.jpg":
			w.Write([]byte("<html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	old := []string{steamItemsURL, steamAssetBase, steamLegacyCDN}
	steamItemsURL, steamAssetBase, steamLegacyCDN = srv.URL+"/items", srv.URL+"/assets/", srv.URL+"/legacy/"
	t.Cleanup(func() {
		steamItemsURL, steamAssetBase, steamLegacyCDN = old[0], old[1], old[2]
		srv.Close()
	})
	return srv, &hits
}

func TestFetchCovers(t *testing.T) {
	img := jpegImage(t)
	srv, hits := fakeSteam(t, img)
	root := t.TempDir()
	cs := NewCoverStore(filepath.Join(root, "covers"), http.DefaultClient)
	cs.BaseURL = "http://local/covers/"

	// Image déjà dans le cache du client Steam (nouvelle disposition).
	steamRoot := filepath.Join(root, "Steam")
	writeFile(t, filepath.Join(steamRoot, "appcache", "librarycache", "570", "deadbeef", "library_600x900.jpg"), string(img), 0)

	games := []game.Game{
		{ID: "steam:570", Name: "Dota 2", SteamAppID: 570},
		{ID: "steam:3354750", Name: "skate.", SteamAppID: 3354750},
		{ID: "dir:aoe", Name: "Age of Empires IV", SteamAppID: 1466860},
		{ID: "epic:a", Name: "Epic", RemoteCover: srv.URL + "/epic/cover.jpg"},
		{ID: "epic:b", Name: "Pas une image", RemoteCover: srv.URL + "/epic/notimage.jpg"},
		{ID: "dir:x", Name: "Sans image"},
		{ID: "dir:y", Name: "Introuvable", SteamAppID: 999},
	}
	got := map[string]string{}
	cs.FetchCovers(games, steamRoot, func(g game.Game, key string) { got[g.ID] = key })

	want := map[string]string{"steam:570": "steam-570", "steam:3354750": "steam-3354750", "dir:aoe": "steam-1466860", "epic:a": CoverKey(games[3])}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for id, k := range want {
		if got[id] != k || !cs.Has(k) {
			t.Errorf("%s : clé %q, en cache=%v", id, got[id], cs.Has(k))
		}
	}
	for _, h := range *hits {
		if strings.Contains(h, "/570/") {
			t.Errorf("Dota 2 devait venir du cache du client Steam, pas du réseau : %s", h)
		}
	}

	// Deuxième passe : tout est en cache ou a échoué, aucun appel réseau.
	before := len(*hits)
	cs.FetchCovers(games, steamRoot, func(game.Game, string) {})
	if len(*hits) != before {
		t.Errorf("appels réseau inutiles : %v", (*hits)[before:])
	}

	// Le serveur local ne sert que les images du cache.
	rec := httptest.NewRecorder()
	cs.ServeHTTP(rec, httptest.NewRequest("GET", "/covers/steam-3354750.jpg", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/jpeg" {
		t.Errorf("image : %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, p := range []string{"/covers/../settings.json", "/covers/settings.json", "/covers/steam-1.jpg"} {
		rec := httptest.NewRecorder()
		cs.ServeHTTP(rec, httptest.NewRequest("GET", p, nil))
		if rec.Code != 404 {
			t.Errorf("%s : %d, attendu 404", p, rec.Code)
		}
	}

	// Ménage : seules les images des jeux encore présents restent.
	writeFile(t, filepath.Join(cs.dir, "notes.txt"), "à moi", 0)
	cs.Prune(map[string]bool{"steam-570": true})
	entries, _ := os.ReadDir(cs.dir)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if strings.Join(left, ",") != "notes.txt,steam-570.jpg" {
		t.Errorf("après ménage : %v", left)
	}
}

func TestSteamLocalCoverOldLayout(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "appcache", "librarycache", "10_library_600x900.jpg"), "x", 0)
	if p := steamLocalCover(root, 10); !strings.HasSuffix(p, "10_library_600x900.jpg") {
		t.Errorf("got %q", p)
	}
	if p := steamLocalCover(root, 11); p != "" {
		t.Errorf("got %q", p)
	}
}

func TestCoverPending(t *testing.T) {
	failedKey := CoverKey(game.Game{SteamAppID: 30})
	list := []game.Game{
		{ID: "a", SteamAppID: 10, Cover: "http://x/a.jpg"},                           // déjà en cache
		{ID: "b", SteamAppID: 20},                                                    // à télécharger
		{ID: "c", SteamAppID: 30},                                                    // déjà en échec
		{ID: "d", Name: "Inconnu"},                                                   // ni Steam ni image : seulement si à rechercher
		{ID: "e", Name: "Autre"},                                                     // à rechercher sur le Steam Store
		{ID: "w", Source: "windows", AppID: "A.B_0123456789abc!App"},                 // fiche du Microsoft Store pas encore demandée
		{ID: "x", Source: "windows", Store: &game.StoreProduct{Checked: time.Now()}}, // fiche sans image
	}
	got := CoverPending(list, []game.Game{list[4]}, func(k string) bool { return k == failedKey })
	want := map[string]bool{"b": true, "e": true, "w": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("coverPending = %v, attendu %v", got, want)
	}
}
