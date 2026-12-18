package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const robloxAppID = "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game"

func TestAppID(t *testing.T) {
	valid := []string{robloxAppID, "Microsoft.624F8B84B80_8wekyb3d8bbwe!ForzaHorizon5", "Microsoft.MinecraftUWP_8wekyb3d8bbwe!App"}
	for _, id := range valid {
		if !validAppID(id) {
			t.Errorf("%q devrait être valide", id)
		}
	}
	invalid := []string{
		"", "Roblox", "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr", // pas d'appli
		"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App extra",      // espace
		`Foo_55nm5eh3cm0pr!App"&calc`,                              // guillemet, &
		"{6D809377-6AF0-444B-8957-A3773F02200E}\\Steam\\steam.exe", // appli Win32 de Get-StartApps
		"ROBLOXCorporation.RobloxGDK_short!Game",                   // identifiant d'éditeur trop court
	}
	for _, id := range invalid {
		if validAppID(id) {
			t.Errorf("%q devrait être refusé", id)
		}
	}

	if got := cleanAppID(`  "shell:AppsFolder\` + robloxAppID + `"  `); got != robloxAppID {
		t.Errorf("cleanAppID : %q", got)
	}
	got := cleanAppIDList([]string{robloxAppID, " ", strings.ToLower(robloxAppID), "shell:appsfolder\\" + robloxAppID})
	if len(got) != 1 || got[0] != robloxAppID {
		t.Errorf("cleanAppIDList : %q", got)
	}
	if f := packageFamily(robloxAppID); f != "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr" {
		t.Errorf("packageFamily : %q", f)
	}
	for id, want := range map[string]string{
		robloxAppID: "Roblox GDK",
		"Microsoft.624F8B84B80_8wekyb3d8bbwe!ForzaHorizon5": "Microsoft.624F8B84B80",
		"Microsoft.MinecraftUWP_8wekyb3d8bbwe!App":          "Minecraft UWP",
	} {
		if got := appIDName(id); got != want {
			t.Errorf("appIDName(%q) = %q, attendu %q", id, got, want)
		}
	}
}

func TestStoreTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Roblox - Windows":                  "Roblox",
		"Minecraft for Windows":             "Minecraft",
		"Forza Horizon 5":                   "Forza Horizon 5",
		"Some Game (PC)":                    "Some Game",
		"Windows":                           "Windows",
		"Halo: The Master Chief Collection": "Halo: The Master Chief Collection",
	} {
		if got := storeTitle(in); got != want {
			t.Errorf("storeTitle(%q) = %q, attendu %q", in, got, want)
		}
	}
}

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

func TestParseStoreLookup(t *testing.T) {
	p, err := parseStoreLookup([]byte(storeRobloxJSON))
	if err != nil || !p.Found {
		t.Fatalf("%+v %v", p, err)
	}
	if p.ProductID != "9PMF91N3LZ3M" || p.Title != "Roblox - Windows" || p.Publisher != "Roblox Corporation" || p.Developer != "" {
		t.Errorf("identité : %+v", p)
	}
	if p.Description != "ROBLOX : DES JEUX FABULEUX. Joue gratuitement & avec tes amis." {
		t.Errorf("description (ShortDescription vide : ProductDescription) : %q", p.Description)
	}
	if p.Released != "11 sept. 2025" {
		t.Errorf("date : %q", p.Released)
	}
	if strings.Join(p.Genres, ",") != "Action et aventure,Famille et enfants,Course et pilotage" {
		t.Errorf("genres (traduits, « Other » écarté) : %q", p.Genres)
	}
	if p.Cover != "https://store-images.s-microsoft.com/image/apps.4.poster?w=600" ||
		p.Hero != "https://store-images.s-microsoft.com/image/apps.3.hero?w=1920" ||
		p.Icon != "https://store-images.s-microsoft.com/image/apps.1.logo" {
		t.Errorf("images : cover=%q hero=%q icon=%q", p.Cover, p.Hero, p.Icon)
	}

	empty, err := parseStoreLookup([]byte(`{"BigIds":[],"HasMorePages":false,"Products":[],"TotalResultCount":0}`))
	if err != nil || empty.Found || empty.Checked.IsZero() {
		t.Errorf("paquet inconnu : %+v %v", empty, err)
	}
	if storeDate("1753-01-01T00:00:00.0000000Z") != "" || storeDate("") != "" {
		t.Error("date bidon du Store : doit être ignorée")
	}
}

func TestScanWindows(t *testing.T) {
	root := t.TempDir()
	// Dossier d'un jeu Xbox, sous un dossier aussi configuré en « autres jeux ».
	content := filepath.Join(root, "XboxGames", "Roblox", "Content")
	writeFile(t, filepath.Join(content, "RobloxPlayerBeta.exe"), "", 2*mb)
	writeFile(t, filepath.Join(root, "XboxGames", "Celeste", "Celeste.exe"), "", 2*mb)

	forza := "Microsoft.624F8B84B80_8wekyb3d8bbwe!ForzaHorizon5"
	s := testSettings(func(s *Settings) {
		s.Windows.Apps = []string{robloxAppID, forza, "pas un appid"}
		s.Other.Folders = []string{filepath.Join(root, "XboxGames")}
	})
	product, _ := parseStoreLookup([]byte(storeRobloxJSON))
	env := scanEnv{
		PackageDirs: map[string]string{"robloxcorporation.robloxgdk_55nm5eh3cm0pr": content},
		Store: map[string]storeProduct{
			"robloxcorporation.robloxgdk_55nm5eh3cm0pr": product,
			"microsoft.624f8b84b80_8wekyb3d8bbwe":       {Found: false, Checked: time.Now()},
		},
	}
	games := scanAll(s, env)
	byID := map[string]Game{}
	for _, g := range games {
		byID[g.ID] = g
	}
	rb, ok := byID["windows:"+strings.ToLower(robloxAppID)]
	if !ok {
		t.Fatalf("Roblox absent : %+v", games)
	}
	if rb.Name != "Roblox" || rb.Source != "windows" || rb.Label != "Windows" || rb.AppID != robloxAppID ||
		rb.LaunchURL != `shell:AppsFolder\`+robloxAppID || rb.InstallDir != content || rb.Exe != "" || rb.Direct() {
		t.Errorf("Roblox : %+v", rb)
	}
	if rb.RemoteCover != product.Cover || coverKey(rb) == "" || rb.Store == nil {
		t.Errorf("jaquette du Store : %+v", rb)
	}
	fz := byID["windows:"+strings.ToLower(forza)]
	if fz.Name != "Microsoft.624F8B84B80" || fz.RemoteCover != "" || fz.InstallDir != "" {
		t.Errorf("jeu inconnu du Store et sans dossier : %+v", fz)
	}
	// Le dossier du jeu Windows n'est pas repris comme « autre jeu » ; Celeste, si.
	var others []string
	for _, g := range games {
		if g.Source == "other" {
			others = append(others, g.Name)
		}
	}
	if strings.Join(others, ",") != "Celeste" {
		t.Errorf("autres jeux : %q", others)
	}
	if len(games) != 3 {
		t.Errorf("%d jeux, attendu 3 (l'AppId invalide est ignoré)", len(games))
	}

	// Désactivé : aucun jeu Windows.
	s.Windows.Enabled = false
	for _, g := range scanAll(s, env) {
		if g.Source == "windows" {
			t.Fatalf("jeu Windows alors que la section est désactivée : %+v", g)
		}
	}
}

// Un jeu Windows pas encore demandé au Store n'est pas cherché sur Steam sous son
// nom provisoire ; inconnu du Store, il l'est.
func TestWindowsGamesSteamSearch(t *testing.T) {
	cache := loadCoverCache("")
	games := []Game{
		{ID: "a", Name: "Roblox GDK", Source: "windows"},
		{ID: "b", Name: "Forza Horizon 5", Source: "windows", Store: &storeProduct{Checked: time.Now()}},
	}
	todo := applyCachedCovers(games, cache, time.Now())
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
			q.Get("value") == packageFamily(robloxAppID):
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
	old := storeLookupURL
	storeLookupURL = srv.URL + "/lookup"
	t.Cleanup(func() { storeLookupURL = old; srv.Close() })
	return srv, &hits
}

func TestStoreProductCache(t *testing.T) {
	srv, hits := fakeStore(t, testJPEG(t))
	client := srv.Client()
	dir := t.TempDir()
	cache := loadDetailsCache(filepath.Join(dir, "details.json"))

	p, fetched := cache.storeProduct(client, packageFamily(robloxAppID))
	if !fetched || !p.Found || p.Title != "Roblox - Windows" {
		t.Fatalf("première demande : %+v fetched=%v", p, fetched)
	}
	// Relu depuis le disque : plus d'appel au Store.
	n := len(*hits)
	again := loadDetailsCache(filepath.Join(dir, "details.json"))
	if p2, fetched := again.storeProduct(client, strings.ToUpper(packageFamily(robloxAppID))); fetched || p2.Title != p.Title || len(*hits) != n {
		t.Fatalf("depuis le cache : %+v fetched=%v appels=%v", p2, fetched, (*hits)[n:])
	}
	if snap := again.storeSnapshot(); !snap["robloxcorporation.robloxgdk_55nm5eh3cm0pr"].Found {
		t.Errorf("instantané pour le scan : %+v", snap)
	}

	// Inconnu du Store : mémorisé, redemandé seulement après 3 jours.
	if p, fetched := cache.storeProduct(client, "Foo.Bar_55nm5eh3cm0pr"); !fetched || p.Found {
		t.Fatalf("paquet inconnu : %+v", p)
	}
	n = len(*hits)
	if _, fetched := cache.storeProduct(client, "Foo.Bar_55nm5eh3cm0pr"); fetched || len(*hits) != n {
		t.Fatal("paquet inconnu redemandé tout de suite")
	}
	if _, stale := cache.getStore("Foo.Bar_55nm5eh3cm0pr", time.Now().Add(detailsRetryAfter+time.Hour)); !stale {
		t.Fatal("après 3 jours, le paquet inconnu doit être redemandé")
	}

	// Store injoignable : rien n'est mémorisé.
	storeLookupURL = "http://127.0.0.1:1/lookup"
	if _, fetched := cache.storeProduct(client, "Other.Game_55nm5eh3cm0pr"); fetched {
		t.Fatal("erreur réseau comptée comme une fiche")
	}
	if _, stale := cache.getStore("Other.Game_55nm5eh3cm0pr", time.Now()); !stale {
		t.Fatal("erreur réseau mémorisée")
	}
}

// Fiche d'un jeu Windows : textes du Store, fond, et icône à la place du logo ;
// pas de recherche Steam.
func TestLoadDetailsWindows(t *testing.T) {
	srv, _ := fakeStore(t, testJPEG(t))
	client := srv.Client()
	dir := t.TempDir()
	cs := newCoverStore(filepath.Join(dir, "covers"), client)
	cache := loadDetailsCache(filepath.Join(dir, "details.json"))
	steamAsked := false
	src := detailsSource{
		client: client, images: cs, cache: cache,
		findSteam: func(Game) int { steamAsked = true; return 0 },
		store: func(g Game) storeProduct {
			p, _ := cache.storeProduct(client, packageFamily(g.AppID))
			return p
		},
	}
	// Fiche ouverte avant que le scan ne connaisse le Store (g.Store nil, pas de jaquette).
	g := scanWindows([]string{robloxAppID}, scanEnv{})[0]
	d := src.loadDetails(g)
	if d.Source != "store" || !strings.HasPrefix(d.Description, "ROBLOX") || d.Released != "11 sept. 2025" ||
		d.Developers[0] != "Roblox Corporation" || d.Publishers[0] != "Roblox Corporation" || len(d.Genres) != 3 {
		t.Fatalf("textes : %+v", d)
	}
	if !strings.HasPrefix(d.Hero, "hero-url-") || !strings.HasPrefix(d.Icon, "icon-url-") || d.Logo != "" ||
		!cs.has(d.Hero) || !cs.has(d.Icon) {
		t.Fatalf("images : %+v", d)
	}
	if steamAsked {
		t.Error("jeu trouvé sur le Store : pas de recherche Steam")
	}
	// Le scan suivant donne la même jaquette : les images de la fiche lui restent attachées.
	p, _ := cache.getStore(packageFamily(robloxAppID), time.Now())
	scanned := scanWindows([]string{robloxAppID}, scanEnv{Store: map[string]storeProduct{
		strings.ToLower(packageFamily(robloxAppID)): p}})[0]
	if d.Hero != "hero-"+coverKey(scanned) {
		t.Errorf("clé de la fiche %q, jaquette du scan %q", d.Hero, coverKey(scanned))
	}
	// L'icône est servie par le serveur local comme les autres images.
	rec := httptest.NewRecorder()
	cs.ServeHTTP(rec, httptest.NewRequest("GET", "/covers/"+d.Icon+".jpg", nil))
	if rec.Code != 200 {
		t.Errorf("icône non servie : %d", rec.Code)
	}
}

func TestWindowsSettingsDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	// Fichier d'une version précédente : ni « windows » ni « launch ».
	if err := os.WriteFile(path, []byte(`{"steam":{"enabled":true},"log":{"level":"info"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := loadSettings(path)
	if err != nil || !s.Windows.Enabled || !s.Launch.Minimize {
		t.Fatalf("valeurs par défaut : %+v %v", s, err)
	}
	s.Launch.Minimize = false
	s.Windows.Apps = []string{" shell:AppsFolder\\" + robloxAppID, robloxAppID}
	s = s.normalized()
	if len(s.Windows.Apps) != 1 || s.Windows.Apps[0] != robloxAppID {
		t.Fatalf("AppId nettoyés : %q", s.Windows.Apps)
	}
	if err := saveSettings(path, s); err != nil {
		t.Fatal(err)
	}
	if back, _ := loadSettings(path); back.Launch.Minimize || len(back.Windows.Apps) != 1 {
		t.Fatalf("relu : %+v", back)
	}
	if bad := invalidAppIDs([]string{robloxAppID, "Roblox"}); len(bad) != 1 || bad[0] != "Roblox" {
		t.Errorf("invalidAppIDs : %q", bad)
	}
}

// Dernier lancement : repris de settings.json par le scan ; effets activés par défaut.
func TestPlayedAndEffects(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "Celeste", "Celeste.exe"), "", 2*mb)
	s := testSettings(func(s *Settings) { s.Other.Folders = []string{root} })
	games := scanAll(s, scanEnv{})
	if len(games) != 1 || games[0].LastPlayed != 0 {
		t.Fatalf("jamais lancé : %+v", games)
	}
	s.Played = map[string]int64{games[0].ID: 1766000000}
	if g := scanAll(s, scanEnv{})[0]; g.LastPlayed != 1766000000 {
		t.Fatalf("dernier lancement : %d", g.LastPlayed)
	}

	e := defaultSettings().Effects
	if !e.LaunchAnimation || !e.GameColor || !e.Tilt || !e.Cascade || !e.ConsoleMotion || !e.Recent {
		t.Errorf("effets par défaut : %+v", e)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(path, []byte(`{"effects":{"tilt":false},"display":{"sort":"played"}}`), 0o644)
	got, err := loadSettings(path)
	if err != nil || got.Effects.Tilt || !got.Effects.Cascade || got.Display.Sort != "played" {
		t.Errorf("relu : %+v %v", got, err)
	}
}
