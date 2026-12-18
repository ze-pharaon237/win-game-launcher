package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Fiche d'un jeu : grande image de fond, logo et textes (description, genres,
// développeur, éditeur, date de sortie).
//
// Les textes viennent du catalogue du launcher Epic (jeux Epic), du Microsoft
// Store (jeux Windows, voir store.go), sinon du Steam Store (jeux Steam, ou jeu Steam trouvé par son nom pour la jaquette) :
// api/appdetails, en français, sans compte. Ils sont gardés dans details.json.
//
// Les images sont mises en cache dans covers\ comme les jaquettes :
// hero-<clé de la jaquette>.jpg, logo-<clé de la jaquette>.jpg et, pour un jeu
// Windows, icon-<clé de la jaquette>.jpg (icône carrée de l'appli). Pour un jeu
// Steam, on reprend d'abord celles du client Steam (appcache\librarycache).

var steamAppDetailsURL = "https://store.steampowered.com/api/appdetails"

const (
	detailsCacheVersion = 1
	detailsRetryAfter   = 3 * 24 * time.Hour  // jeu sans fiche Steam : nouvel essai après ce délai
	detailsRefreshAfter = 90 * 24 * time.Hour // fiche trouvée : relue après ce délai
)

// GameDetails est envoyé à l'interface.
type GameDetails struct {
	Hero        string   `json:"hero"` // adresse locale de l'image de fond, vide si aucune
	Logo        string   `json:"logo"` // adresse locale du logo, vide si aucun
	Icon        string   `json:"icon"` // adresse locale de l'icône carrée (jeu Windows), vide si aucune
	Description string   `json:"description"`
	Genres      []string `json:"genres"`
	Developers  []string `json:"developers"`
	Publishers  []string `json:"publishers"`
	Released    string   `json:"released"` // tel que donné par la source (« 24 févr. 2022 »)
	Source      string   `json:"source"`   // d'où viennent les textes : "steam", "epic", "store" ou ""
	SizeBytes   int64    `json:"sizeBytes"`
}

// steamText : textes d'un jeu Steam, tels que mis en cache.
type steamText struct {
	Found       bool      `json:"found"`
	Checked     time.Time `json:"checked"`
	Description string    `json:"description,omitempty"`
	Genres      []string  `json:"genres,omitempty"`
	Developers  []string  `json:"developers,omitempty"`
	Publishers  []string  `json:"publishers,omitempty"`
	Released    string    `json:"released,omitempty"`
}

type detailsCache struct {
	path string
	mu   sync.Mutex

	Version int                     `json:"version"`
	Steam   map[string]steamText    `json:"steam"` // par appid
	Store   map[string]storeProduct `json:"store"` // Microsoft Store, par nom de paquet (en minuscules)
}

func loadDetailsCache(path string) *detailsCache {
	c := &detailsCache{path: path, Steam: map[string]steamText{}}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, c); err != nil || c.Version != detailsCacheVersion {
			if err != nil {
				logWarn("details", path, "cache des fiches illisible, il sera recréé : %v", err)
			}
			c.Steam, c.Store = map[string]steamText{}, map[string]storeProduct{}
		}
	}
	if c.Steam == nil {
		c.Steam = map[string]steamText{}
	}
	if c.Store == nil {
		c.Store = map[string]storeProduct{}
	}
	c.Version = detailsCacheVersion
	return c
}

// get renvoie les textes en cache, et s'il faut (re)demander à Steam.
func (c *detailsCache) get(appID int, now time.Time) (t steamText, stale bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	t, ok := c.Steam[strconv.Itoa(appID)]
	switch {
	case !ok:
		return t, true
	case t.Found:
		return t, now.Sub(t.Checked) > detailsRefreshAfter
	default:
		return t, now.Sub(t.Checked) > detailsRetryAfter
	}
}

func (c *detailsCache) put(appID int, t steamText) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Steam[strconv.Itoa(appID)] = t
	c.saveLocked()
}

// getStore renvoie la fiche du Store en cache d'un paquet, et s'il faut la (re)demander.
func (c *detailsCache) getStore(family string, now time.Time) (p storeProduct, stale bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, ok := c.Store[strings.ToLower(family)]
	switch {
	case !ok:
		return p, true
	case p.Found:
		return p, now.Sub(p.Checked) > detailsRefreshAfter
	default:
		return p, now.Sub(p.Checked) > detailsRetryAfter
	}
}

func (c *detailsCache) putStore(family string, p storeProduct) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Store[strings.ToLower(family)] = p
	c.saveLocked()
}

// storeSnapshot : copie des fiches du Store en cache, pour le scan.
func (c *detailsCache) storeSnapshot() map[string]storeProduct {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]storeProduct, len(c.Store))
	for k, v := range c.Store {
		out[k] = v
	}
	return out
}

// saveLocked écrit details.json ; c.mu doit être pris.
func (c *detailsCache) saveLocked() {
	if c.path == "" {
		return
	}
	data, err := json.Marshal(c)
	if err == nil {
		tmp := c.path + ".tmp"
		if err = os.WriteFile(tmp, data, 0o644); err == nil {
			err = os.Rename(tmp, c.path)
		}
	}
	if err != nil {
		logWarn("details", c.path, "impossible d'enregistrer le cache des fiches : %v", err)
	}
}

var htmlTagRe = regexp.MustCompile(`<[^>]*>`)

// plainText retire les balises et les entités HTML (&quot;…) d'un texte Steam.
func plainText(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(html.UnescapeString(s)), " ")
}

// fetchSteamText demande au Steam Store la description d'un jeu, en français.
// found vaut false si Steam ne connaît pas (ou plus) ce jeu.
func fetchSteamText(client *http.Client, appID int) (steamText, error) {
	q := url.Values{"appids": {strconv.Itoa(appID)}, "l": {"french"}, "cc": {"FR"}}
	resp, err := client.Get(steamAppDetailsURL + "?" + q.Encode())
	if err != nil {
		return steamText{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return steamText{}, errRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return steamText{}, fmt.Errorf("Steam Store : HTTP %d", resp.StatusCode)
	}
	var body map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			ShortDescription string   `json:"short_description"`
			Developers       []string `json:"developers"`
			Publishers       []string `json:"publishers"`
			Genres           []struct {
				Description string `json:"description"`
			} `json:"genres"`
			ReleaseDate struct {
				Date string `json:"date"`
			} `json:"release_date"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return steamText{}, err
	}
	t := steamText{Checked: time.Now()}
	it, ok := body[strconv.Itoa(appID)]
	if !ok || !it.Success {
		return t, nil
	}
	t.Found = true
	t.Description = plainText(it.Data.ShortDescription)
	t.Developers = it.Data.Developers
	t.Publishers = it.Data.Publishers
	t.Released = it.Data.ReleaseDate.Date
	for _, g := range it.Data.Genres {
		t.Genres = append(t.Genres, g.Description)
	}
	return t, nil
}

// detailImage met en cache une image de fiche (prefix « hero » ou « logo ») et
// renvoie sa clé, vide si aucune n'est disponible. local est une image déjà sur
// le disque (client Steam), urls les adresses à essayer ensuite.
func (cs *coverStore) detailImage(key, local string, urls []string) string {
	if cs.has(key) {
		return key
	}
	if cs.hasFailed(key) {
		return ""
	}
	if local != "" && cs.copyLocal(key, local) == nil {
		logDebug("details", local, "%s : image reprise du cache du client Steam", key)
		return key
	}
	var todo []string
	for _, u := range urls {
		if u != "" {
			todo = append(todo, u)
		}
	}
	if len(todo) == 0 {
		cs.markFailed(key)
		return ""
	}
	if err := cs.download(key, todo); err != nil {
		cs.markFailed(key)
		logDebug("details", "", "%s : %v", key, err)
		return ""
	}
	return key
}

// steamDetailImages : fond et logo d'un jeu Steam (client Steam, puis API, puis adresses classiques).
func (cs *coverStore) steamDetailImages(base string, appID int, steamRoot string) (hero, logo string) {
	heroKey, logoKey := "hero-"+base, "logo-"+base
	need := func(k string) bool { return !cs.has(k) && !cs.hasFailed(k) }
	var assets steamAssets
	if need(heroKey) || need(logoKey) {
		if all, err := steamGetAssets(cs.client, []int{appID}); err == nil {
			assets = all[appID]
		} else {
			logDebug("details", "", "jeu Steam %d : adresses des images indisponibles : %v", appID, err)
		}
	}
	legacy := steamLegacyCDN + strconv.Itoa(appID) + "/"
	hero = cs.detailImage(heroKey,
		steamLocalImage(steamRoot, appID, "library_hero", "library_hero.jpg", "library_hero_2x.jpg"),
		[]string{assets.assetURL(assets.LibraryHero), legacy + "library_hero.jpg"})
	logo = cs.detailImage(logoKey,
		steamLocalImage(steamRoot, appID, "logo", "logo.png", "logo_2x.png"),
		[]string{assets.assetURL(assets.LibraryLogo), legacy + "logo.png"})
	return hero, logo
}

// dirSize additionne la taille des fichiers d'un dossier.
func dirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // dossier illisible : on continue avec le reste
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}

// detailsSource regroupe ce qu'il faut pour remplir une fiche.
type detailsSource struct {
	client     *http.Client
	images     *coverStore
	cache      *detailsCache
	steamRoot  string
	findSteam  func(g Game) int          // jeu Steam d'un jeu hors Steam (recherche par le nom), 0 si aucun
	store      func(g Game) storeProduct // fiche du Microsoft Store d'un jeu Windows (cache ou réseau)
	coverFound func(g Game)              // un jeu vient de recevoir un jeu Steam : sa jaquette peut suivre
}

// loadDetails remplit la fiche d'un jeu, sans la taille du dossier. Les images
// sont des clés du cache (à transformer en adresses par l'appelant).
func (src detailsSource) loadDetails(g Game) GameDetails {
	var d GameDetails
	base := coverKey(g)

	// 1. Catalogue du launcher Epic.
	if e := g.Epic; e != nil {
		if e.Description != "" {
			d.Description, d.Source = e.Description, "epic"
		}
		if e.Developer != "" {
			d.Developers = []string{e.Developer}
		}
		if base != "" {
			d.Hero = src.images.detailImage("hero-"+base, "", []string{e.Hero})
			d.Logo = src.images.detailImage("logo-"+base, "", []string{e.Logo})
		}
	}

	// 1 bis. Microsoft Store, pour un jeu Windows. Le Store n'a pas de logo
	// détouré : son « Logo » est l'icône carrée de l'appli, affichée à côté du titre.
	if g.Source == "windows" && src.store != nil {
		p := src.store(g)
		if g.Store == nil && p.Found {
			// Fiche ouverte avant que le scan ne connaisse le Store : même jaquette que le prochain scan.
			g.RemoteCover = p.Cover
			if g.RemoteCover == "" {
				g.RemoteCover = p.Hero
			}
			base = coverKey(g)
		}
		if p.Found {
			if p.Description != "" {
				d.Description, d.Source = p.Description, "store"
			}
			d.Genres, d.Released = p.Genres, p.Released
			if p.Developer != "" {
				d.Developers = []string{p.Developer}
			} else if p.Publisher != "" {
				d.Developers = []string{p.Publisher}
			}
			if p.Publisher != "" {
				d.Publishers = []string{p.Publisher}
			}
			if base != "" {
				d.Hero = src.images.detailImage("hero-"+base, "", []string{p.Hero})
				d.Icon = src.images.detailImage("icon-"+base, "", []string{p.Icon})
			}
		}
	}

	// 2. Steam : jeu Steam, ou jeu Steam trouvé par son nom.
	appID := g.SteamAppID
	if appID == 0 && (d.Description == "" || d.Hero == "") && src.findSteam != nil {
		if appID = src.findSteam(g); appID != 0 {
			g.SteamAppID = appID
			if g.RemoteCover == "" {
				base = coverKey(g)
				if src.coverFound != nil {
					src.coverFound(g)
				}
			}
		}
	}
	if appID == 0 {
		return d
	}
	if d.Description == "" {
		t, stale := src.cache.get(appID, time.Now())
		if stale {
			fresh, err := fetchSteamText(src.client, appID)
			if err != nil {
				logWarn("details", "", "%q : fiche Steam %d indisponible : %v", g.Name, appID, err)
			} else {
				t = fresh
				src.cache.put(appID, t)
				logInfo("details", "", "%q : fiche Steam %d %s", g.Name, appID,
					map[bool]string{true: "téléchargée", false: "absente du Steam Store"}[t.Found])
			}
		}
		if t.Found {
			d.Description, d.Source = t.Description, "steam"
			d.Genres, d.Publishers, d.Released = t.Genres, t.Publishers, t.Released
			if len(d.Developers) == 0 {
				d.Developers = t.Developers
			}
		}
	}
	if base != "" && (d.Hero == "" || d.Logo == "") {
		hero, logo := src.images.steamDetailImages(base, appID, src.steamRoot)
		if d.Hero == "" {
			d.Hero = hero
		}
		if d.Logo == "" {
			d.Logo = logo
		}
	}
	return d
}
