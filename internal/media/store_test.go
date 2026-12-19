package media

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gamelauncher/internal/game"
	"gamelauncher/internal/sources/msstore"
)

// Réponse de displaycatalog réduite à ce qui sert, d'après celle de Roblox.
const storeRobloxJSON = `{"BigIds":["9PMF91N3LZ3M"],"Products":[{
  "ProductId":"9PMF91N3LZ3M","ProductKind":"Game",
  "LocalizedProperties":[{
    "DeveloperName":"","PublisherName":"Roblox Corporation",
    "ProductTitle":"Roblox - Windows","ShortDescription":"",
    "ProductDescription":"ROBLOX : DES JEUX FABULEUX.\r\n\r\nJoue gratuitement &amp; avec tes amis.",
    "Images":[
      {"ImagePurpose":"Logo","Uri":"//store-images.s-microsoft.com/image/apps.1.logo","Width":300,"Height":300},
      {"ImagePurpose":"BoxArt","Uri":"//store-images.s-microsoft.com/image/apps.2.boxart","Width":1080,"Height":1080},
      {"ImagePurpose":"SuperHeroArt","Uri":"//store-images.s-microsoft.com/image/apps.3.hero","Width":1920,"Height":1080},
      {"ImagePurpose":"Poster","Uri":"//store-images.s-microsoft.com/image/apps.4.poster","Width":1440,"Height":2160},
      {"ImagePurpose":"Screenshot","Uri":"//store-images.s-microsoft.com/image/apps.5.shot","Width":1920,"Height":1080}]}],
  "MarketProperties":[{"OriginalReleaseDate":"2025-09-11T17:00:00.0000000Z"}],
  "Properties":{"Category":"Action & adventure","Categories":["Action & adventure","Family & kids","Other","Racing & flying"]}
}]}`

// Un jeu Windows pas encore demandé au Store n'est pas cherché sur Steam sous son
// nom provisoire ; inconnu du Store, il l'est.
func TestWindowsGamesSteamSearch(t *testing.T) {
	cache := LoadCoverCache("")
	games := []game.Game{
		{ID: "a", Name: "Roblox GDK", Source: "windows"},
		{ID: "b", Name: "Forza Horizon 5", Source: "windows", Store: &game.StoreProduct{Checked: time.Now()}},
	}
	todo := ApplyCachedCovers(games, cache, time.Now())
	if len(todo) != 1 || todo[0].ID != "b" {
		t.Fatalf("à chercher sur Steam : %+v", todo)
	}
}

// Faux Microsoft Store, en HTTPS comme le vrai : la fiche de Roblox (images sur le
// même serveur), rien pour les autres paquets. Utiliser srv.Client(), qui connaît son certificat.
func fakeStore(t *testing.T, img []byte) (*httptest.Server, *[]string) {
	var mu sync.Mutex
	var hits []string
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits = append(hits, r.URL.Path+"?"+r.URL.RawQuery)
		mu.Unlock()
		q := r.URL.Query()
		switch {
		case r.URL.Path == "/lookup" && q.Get("alternateId") == "PackageFamilyName" &&
			q.Get("value") == msstore.PackageFamily(robloxAppID):
			if q.Get("languages") != "fr-FR" || q.Get("market") != "FR" {
				t.Errorf("fiche à demander en français : %s", r.URL.RawQuery)
			}
			w.Write([]byte(strings.ReplaceAll(storeRobloxJSON, "//store-images.s-microsoft.com", "//"+r.Host)))
		case r.URL.Path == "/lookup":
			w.Write([]byte(`{"BigIds":[],"Products":[]}`))
		case strings.HasPrefix(r.URL.Path, "/image/"):
			w.Write(img)
		default:
			http.NotFound(w, r)
		}
	}))
	old := msstore.LookupURL
	msstore.LookupURL = srv.URL + "/lookup"
	t.Cleanup(func() { msstore.LookupURL = old; srv.Close() })
	return srv, &hits
}

func TestStoreProductCache(t *testing.T) {
	srv, hits := fakeStore(t, jpegImage(t))
	client := srv.Client()
	dir := t.TempDir()
	cache := LoadDetailsCache(filepath.Join(dir, "details.json"))

	p, fetched := cache.StoreProduct(client, msstore.PackageFamily(robloxAppID))
	if !fetched || !p.Found || p.Title != "Roblox - Windows" {
		t.Fatalf("première demande : %+v fetched=%v", p, fetched)
	}
	// Relu depuis le disque : plus d'appel au Store.
	n := len(*hits)
	again := LoadDetailsCache(filepath.Join(dir, "details.json"))
	if p2, fetched := again.StoreProduct(client, strings.ToUpper(msstore.PackageFamily(robloxAppID))); fetched || p2.Title != p.Title || len(*hits) != n {
		t.Fatalf("depuis le cache : %+v fetched=%v appels=%v", p2, fetched, (*hits)[n:])
	}
	if snap := again.StoreSnapshot(); !snap["robloxcorporation.robloxgdk_55nm5eh3cm0pr"].Found {
		t.Errorf("instantané pour le scan : %+v", snap)
	}

	// Inconnu du Store : mémorisé, redemandé seulement après 3 jours.
	if p, fetched := cache.StoreProduct(client, "Foo.Bar_55nm5eh3cm0pr"); !fetched || p.Found {
		t.Fatalf("paquet inconnu : %+v", p)
	}
	n = len(*hits)
	if _, fetched := cache.StoreProduct(client, "Foo.Bar_55nm5eh3cm0pr"); fetched || len(*hits) != n {
		t.Fatal("paquet inconnu redemandé tout de suite")
	}
	if _, stale := cache.getStore("Foo.Bar_55nm5eh3cm0pr", time.Now().Add(detailsRetryAfter+time.Hour)); !stale {
		t.Fatal("après 3 jours, le paquet inconnu doit être redemandé")
	}

	// Store injoignable : rien n'est mémorisé.
	msstore.LookupURL = "http://127.0.0.1:1/lookup"
	if _, fetched := cache.StoreProduct(client, "Other.Game_55nm5eh3cm0pr"); fetched {
		t.Fatal("erreur réseau comptée comme une fiche")
	}
	if _, stale := cache.getStore("Other.Game_55nm5eh3cm0pr", time.Now()); !stale {
		t.Fatal("erreur réseau mémorisée")
	}
}

// Fiche d'un jeu Windows : textes du Store, fond, et icône à la place du logo ;
// pas de recherche Steam.
func TestLoadDetailsWindows(t *testing.T) {
	srv, _ := fakeStore(t, jpegImage(t))
	client := srv.Client()
	dir := t.TempDir()
	cs := NewCoverStore(filepath.Join(dir, "covers"), client)
	cache := LoadDetailsCache(filepath.Join(dir, "details.json"))
	steamAsked := false
	src := DetailsSource{
		Client: client, Images: cs, Cache: cache,
		FindSteam: func(game.Game) int { steamAsked = true; return 0 },
		Store: func(g game.Game) game.StoreProduct {
			p, _ := cache.StoreProduct(client, msstore.PackageFamily(g.AppID))
			return p
		},
	}
	// Fiche ouverte avant que le scan ne connaisse le Store (g.Store nil, pas de jaquette).
	g := msstore.Scan([]string{robloxAppID}, nil, nil)[0]
	d := src.Load(g)
	if d.Source != "store" || !strings.HasPrefix(d.Description, "ROBLOX") || d.Released != "11 sept. 2025" ||
		d.Developers[0] != "Roblox Corporation" || d.Publishers[0] != "Roblox Corporation" || len(d.Genres) != 3 {
		t.Fatalf("textes : %+v", d)
	}
	if !strings.HasPrefix(d.Hero, "hero-url-") || !strings.HasPrefix(d.Icon, "icon-url-") || d.Logo != "" ||
		!cs.Has(d.Hero) || !cs.Has(d.Icon) {
		t.Fatalf("images : %+v", d)
	}
	if steamAsked {
		t.Error("jeu trouvé sur le Store : pas de recherche Steam")
	}
	// Le scan suivant donne la même jaquette : les images de la fiche lui restent attachées.
	p, _ := cache.getStore(msstore.PackageFamily(robloxAppID), time.Now())
	scanned := msstore.Scan([]string{robloxAppID}, nil, map[string]game.StoreProduct{
		strings.ToLower(msstore.PackageFamily(robloxAppID)): p})[0]
	if d.Hero != "hero-"+CoverKey(scanned) {
		t.Errorf("clé de la fiche %q, jaquette du scan %q", d.Hero, CoverKey(scanned))
	}
	// L'icône est servie par le serveur local comme les autres images.
	rec := httptest.NewRecorder()
	cs.ServeHTTP(rec, httptest.NewRequest("GET", "/covers/"+d.Icon+".jpg", nil))
	if rec.Code != 200 {
		t.Errorf("icône non servie : %d", rec.Code)
	}
}
