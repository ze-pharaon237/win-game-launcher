// Package media s'occupe des images et des fiches des jeux : jaquettes (cache local
// servi à la fenêtre), recherche sur le Steam Store, textes et images des fiches.
package media

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
)

// Jaquettes des jeux qui n'en ont pas (Epic sans cache, Ubisoft, Battle.net,
// autres) : on cherche le jeu par son nom sur le Steam Store, et on prend la
// jaquette du jeu Steam correspondant. Un résultat n'est retenu que si son nom
// correspond à celui du jeu, par ordre de préférence :
//
//  0. identique aux symboles près : « Far Cry® 6 » = « Far Cry 6 » ;
//  1. identique sans la mention d'édition : « Age of Empires IV: Anniversary Edition » ;
//  2. à une ou deux lettres près (faute de frappe), sur un nom long et avec les
//     mêmes numéros : « Horizon Forbiden West », mais jamais « Alan Wake » pour « Alan Wake 2 ».

var steamSearchURL = "https://store.steampowered.com/api/storesearch/"

// Un jeu introuvable sur Steam n'est recherché à nouveau qu'après ce délai.
const CoverRetryAfter = 3 * 24 * time.Hour

// Nombre maximal de recherches Steam par jeu.
const coverMaxQueries = 6

var ErrRateLimited = errors.New("le Steam Store limite le nombre de requêtes")

type steamSearchItem struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Type string `json:"type"`
}

func steamSearch(client *http.Client, term string) ([]steamSearchItem, error) {
	q := url.Values{"term": {term}, "l": {"english"}, "cc": {"US"}}
	resp, err := client.Get(steamSearchURL + "?" + q.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Steam Store : HTTP %d", resp.StatusCode)
	}
	var body struct {
		Items []steamSearchItem `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	return body.Items, nil
}

// Mots de fin de nom qui désignent une édition et pas un autre jeu.
var editionWords = map[string]bool{
	"edition": true, "complete": true, "definitive": true, "anniversary": true, "deluxe": true,
	"ultimate": true, "gold": true, "goty": true, "game": true, "of": true, "the": true, "year": true,
	"enhanced": true, "remastered": true, "remaster": true, "director": true, "directors": true,
	"s": true, "cut": true, "standard": true, "premium": true, "special": true, "collector": true,
	"collectors": true, "legendary": true, "digital": true,
}

var romanNumerals = map[string]bool{"ii": true, "iii": true, "iv": true, "vi": true, "vii": true, "viii": true, "ix": true}

// nameWords : « Horizon Forbidden West™ Complete Edition » -> horizon forbidden west complete edition.
func nameWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// baseTitle retire la mention d'édition en fin de nom.
func baseTitle(s string) string {
	w := nameWords(s)
	for len(w) > 1 && editionWords[w[len(w)-1]] {
		w = w[:len(w)-1]
	}
	return strings.Join(w, "")
}

// titleNumbers : les numéros d'un nom (« Alan Wake 2 » -> 2, « Age of Empires IV » -> iv).
func titleNumbers(s string) string {
	var nums []string
	for _, w := range nameWords(s) {
		if romanNumerals[w] {
			nums = append(nums, w)
			continue
		}
		cur := ""
		for _, r := range w {
			if unicode.IsDigit(r) {
				cur += string(r)
			} else if cur != "" {
				nums, cur = append(nums, cur), ""
			}
		}
		if cur != "" {
			nums = append(nums, cur)
		}
	}
	return strings.Join(nums, ",")
}

func levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// matchTier compare le nom d'un jeu à celui d'un résultat Steam : 0, 1 ou 2
// (voir en tête de fichier), -1 s'ils ne correspondent pas.
func matchTier(name, steamName string) int {
	a, b := game.Alnum(name), game.Alnum(steamName)
	if a == "" || b == "" {
		return -1
	}
	if a == b {
		return 0
	}
	ba, bb := baseTitle(name), baseTitle(steamName)
	if ba == bb {
		return 1
	}
	if titleNumbers(name) != titleNumbers(steamName) {
		return -1
	}
	n := len([]rune(ba))
	switch {
	case n < 10:
		return -1 // trop court : « Inside » et « Insider » sont deux jeux
	case n < 20 && levenshtein(ba, bb) <= 1, n >= 20 && levenshtein(ba, bb) <= 2:
		return 2
	}
	return -1
}

// bestSteamMatch renvoie le résultat qui correspond le mieux à l'un des noms du jeu.
func bestSteamMatch(names []string, items []steamSearchItem) (steamSearchItem, int, bool) {
	best, bestTier := steamSearchItem{}, 99
	for _, it := range items {
		if it.Type != "" && it.Type != "app" {
			continue
		}
		for _, n := range names {
			if t := matchTier(n, it.Name); t >= 0 && t < bestTier {
				best, bestTier = it, t
			}
		}
	}
	return best, bestTier, bestTier != 99
}

// coverNames : les noms possibles d'un jeu (nom affiché, nom découpé, nom de l'exe découpé).
func coverNames(g game.Game) []string {
	seen := map[string]bool{}
	var out []string
	add := func(q string) {
		q = strings.TrimSpace(q)
		// « rocketleague » et « Rocket League » sont deux recherches différentes pour Steam.
		if k := strings.ToLower(q); q != "" && !seen[k] {
			seen[k] = true
			out = append(out, q)
		}
	}
	add(g.Name)
	add(game.SplitCamel(g.Name))
	if g.Exe != "" {
		// « rocketleague » ne donne rien, « RocketLeague.exe » -> « Rocket League ».
		add(game.SplitCamel(strings.TrimSuffix(filepath.Base(g.Exe), filepath.Ext(g.Exe))))
	}
	return out
}

// coverQueries : les recherches à faire, de la plus précise à la plus large.
// Steam ne corrige pas les fautes de frappe : une recherche plus courte
// (« Taxi Life », « Horizon ») ramène le jeu, que matchTier reconnaît ensuite.
func coverQueries(g game.Game) []string {
	names := coverNames(g)
	seen := map[string]bool{}
	var out []string
	add := func(q string) {
		q = strings.TrimSpace(q)
		if k := strings.ToLower(q); q != "" && !seen[k] && len(out) < coverMaxQueries {
			seen[k] = true
			out = append(out, q)
		}
	}
	for _, n := range names {
		add(n)
	}
	for _, sep := range []string{" - ", ": ", " – "} {
		if i := strings.Index(g.Name, sep); i > 0 {
			add(g.Name[:i])
		}
	}
	w := strings.Fields(g.Name)
	for n := len(w) - 1; n >= 1; n-- {
		add(strings.Join(w[:n], " "))
	}
	return out
}

// Pause entre deux recherches pour un même jeu.
var coverQueryPause = 300 * time.Millisecond

// CoverCache mémorise, par nom de jeu, l'appid Steam trouvé (0 = introuvable).
// Version : quand la façon de chercher s'améliore, les « introuvables » des
// versions précédentes sont oubliés pour être recherchés à nouveau.
type CoverCache struct {
	mu      sync.Mutex
	path    string
	Version int                   `json:"version"`
	Entries map[string]CoverEntry `json:"entries"`
}

const coverCacheVersion = 2

type CoverEntry struct {
	AppID   int       `json:"appId"`
	Checked time.Time `json:"checked"`
}

func LoadCoverCache(path string) *CoverCache {
	c := &CoverCache{path: path, Entries: map[string]CoverEntry{}}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, c); err != nil {
			logging.Warn("covers", path, "cache des jaquettes illisible, il sera recréé : %v", err)
			c.Entries = map[string]CoverEntry{}
		}
	}
	if c.Entries == nil {
		c.Entries = map[string]CoverEntry{}
	}
	if c.Version < coverCacheVersion {
		for k, e := range c.Entries {
			if e.AppID == 0 {
				delete(c.Entries, k)
			}
		}
		c.Version = coverCacheVersion
	}
	return c
}

func (c *CoverCache) Get(name string) (CoverEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.Entries[game.Alnum(name)]
	return e, ok
}

func (c *CoverCache) put(name string, appID int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.Entries[game.Alnum(name)] = CoverEntry{AppID: appID, Checked: time.Now()}
	if c.path == "" {
		return
	}
	if data, err := json.Marshal(c); err == nil {
		_ = os.MkdirAll(filepath.Dir(c.path), 0o755)
		if err := os.WriteFile(c.path, data, 0o644); err != nil {
			logging.Warn("covers", c.path, "impossible d'enregistrer le cache des jaquettes : %v", err)
		}
	}
}

// ApplyCachedCovers donne leur jeu Steam aux jeux déjà connus du cache, et
// renvoie les jeux à rechercher sur le Steam Store.
func ApplyCachedCovers(games []game.Game, cache *CoverCache, now time.Time) (todo []game.Game) {
	fromCache, notFound := 0, 0
	for i := range games {
		g := &games[i]
		if g.SteamAppID != 0 || g.RemoteCover != "" {
			continue // jeu Steam, ou jaquette Epic ou Microsoft Store connue
		}
		if g.Source == "windows" && g.Store == nil {
			continue // jeu Windows pas encore demandé au Microsoft Store : son nom n'est que provisoire
		}
		e, ok := cache.Get(g.Name)
		switch {
		case ok && e.AppID != 0:
			g.SteamAppID = e.AppID
			fromCache++
			logging.Debug("covers", "", "%q : jaquette Steam %d (cache)", g.Name, e.AppID)
		case ok && now.Sub(e.Checked) < CoverRetryAfter:
			notFound++
			logging.Debug("covers", "", "%q : introuvable sur le Steam Store le %s, nouvel essai après le %s (ou en renommant le jeu)",
				g.Name, e.Checked.Format("2006-01-02"), e.Checked.Add(CoverRetryAfter).Format("2006-01-02"))
		default:
			todo = append(todo, *g)
		}
	}
	logging.Info("covers", cache.path, "jaquettes des jeux hors Steam : %d depuis le cache, %d introuvables récemment, %d à rechercher",
		fromCache, notFound, len(todo))
	return todo
}

// LookupCover cherche la jaquette d'un jeu sur le Steam Store et met le cache à jour.
func LookupCover(client *http.Client, cache *CoverCache, g game.Game) (appID int, err error) {
	queries := coverQueries(g)
	names := coverNames(g)
	tierText := []string{"nom identique", "même nom, autre édition", "nom proche (faute de frappe ?)"}
	for i, q := range queries {
		if i > 0 {
			time.Sleep(coverQueryPause)
		}
		items, err := steamSearch(client, q)
		if err != nil {
			return 0, err // erreur réseau : on ne mémorise rien, on réessaiera
		}
		found := make([]string, 0, len(items))
		for _, it := range items {
			found = append(found, fmt.Sprintf("%s (%d)", it.Name, it.ID))
		}
		logging.Debug("covers", "", "%q : recherche Steam %q -> %d résultats %v", g.Name, q, len(items), found)
		if it, tier, ok := bestSteamMatch(names, items); ok {
			logging.Info("covers", "", "%q : jaquette de %q (jeu Steam %d), %s, recherche %q", g.Name, it.Name, it.ID, tierText[tier], q)
			cache.put(g.Name, it.ID)
			return it.ID, nil
		}
	}
	logging.Info("covers", "", "%q : aucun jeu au nom identique sur le Steam Store (recherches %q)", g.Name, queries)
	cache.put(g.Name, 0)
	return 0, nil
}

// CoverPending : jeux sans jaquette pour lesquels la passe de jaquettes va
// encore faire quelque chose (téléchargement, recherche sur le Steam Store,
// fiche du Microsoft Store). L'interface les affiche « en cours » plutôt
// qu'« introuvable ». failed : images déjà en échec pendant cette session.
func CoverPending(list, todo []game.Game, failed func(key string) bool) map[string]bool {
	ids := map[string]bool{}
	for _, g := range list {
		if g.Cover != "" {
			continue
		}
		key := CoverKey(g)
		if (key != "" && !failed(key)) || (g.Source == "windows" && g.Store == nil) {
			ids[g.ID] = true
		}
	}
	for _, g := range todo {
		ids[g.ID] = true
	}
	return ids
}
