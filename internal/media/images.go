package media

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
)

// Cache des jaquettes : chaque image est téléchargée une seule fois dans le
// dossier covers\ de l'appli, puis servie à la fenêtre par un petit serveur
// local (127.0.0.1). Une actualisation ne refait aucun appel réseau pour les
// images déjà présentes.
//
// Fichiers : steam-<appid>.jpg (jeu Steam, ou trouvé par son nom sur Steam),
// url-<empreinte>.jpg (image d'origine connue, comme le catalogue Epic), et pour
// la fiche du jeu hero-<clé>.jpg (grande image de fond), logo-<clé>.jpg (logo,
// souvent un PNG malgré l'extension) et icon-<clé>.jpg (icône d'un jeu Windows).
//
// Pour un jeu Steam, dans l'ordre :
//  1. l'image que le client Steam a déjà sur le disque (appcache\librarycache) ;
//  2. les adresses exactes données par l'API Steam (les jeux récents rangent
//     leurs images sous un identifiant : l'adresse classique répond 404) ;
//  3. les adresses classiques du CDN, pour les jeux plus anciens.

var (
	steamItemsURL  = "https://api.steampowered.com/IStoreBrowseService/GetItems/v1/"
	steamAssetBase = "https://shared.akamai.steamstatic.com/store_item_assets/"
	steamLegacyCDN = "https://cdn.cloudflare.steamstatic.com/steam/apps/"
)

const (
	coverMaxBytes   = 10 << 20
	steamItemsBatch = 50
)

var coverFileRe = regexp.MustCompile(`^((hero|logo|icon)-)?(steam-[0-9]+|url-[0-9a-f]{16})\.jpg$`)

// CoverKey : nom du fichier en cache d'un jeu, sans extension ; vide si le jeu n'a pas d'image connue.
func CoverKey(g game.Game) string {
	switch {
	case g.SteamAppID != 0:
		return "steam-" + strconv.Itoa(g.SteamAppID)
	case g.RemoteCover != "":
		sum := sha1.Sum([]byte(g.RemoteCover))
		return "url-" + hex.EncodeToString(sum[:8])
	}
	return ""
}

type CoverStore struct {
	dir     string // <dossier de l'appli>\covers
	BaseURL string // http://127.0.0.1:<port>/covers/
	client  *http.Client

	mu     sync.Mutex
	failed map[string]bool // images introuvables pendant cette session : pas de nouvel essai
}

func NewCoverStore(dir string, client *http.Client) *CoverStore {
	return &CoverStore{dir: dir, client: client, failed: map[string]bool{}}
}

func (cs *CoverStore) path(key string) string { return filepath.Join(cs.dir, key+".jpg") }
func (cs *CoverStore) URL(key string) string  { return cs.BaseURL + key + ".jpg" }
func (cs *CoverStore) Has(key string) bool    { return files.IsFile(cs.path(key)) }

func (cs *CoverStore) HasFailed(key string) bool {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	return cs.failed[key]
}

func (cs *CoverStore) markFailed(key string) {
	cs.mu.Lock()
	defer cs.mu.Unlock()
	cs.failed[key] = true
}

// save écrit l'image en passant par un fichier temporaire.
func (cs *CoverStore) save(key string, data []byte) error {
	if err := os.MkdirAll(cs.dir, 0o755); err != nil {
		return err
	}
	tmp := cs.path(key) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, cs.path(key))
}

// download essaie chaque adresse dans l'ordre et garde la première image valide.
func (cs *CoverStore) download(key string, urls []string) error {
	var tried []string
	for _, u := range urls {
		data, err := cs.fetch(u)
		if err != nil {
			logging.Debug("covers", u, "%s : %v", key, err)
			tried = append(tried, err.Error())
			continue
		}
		if err := cs.save(key, data); err != nil {
			return err
		}
		logging.Debug("covers", u, "%s : image téléchargée (%d Ko)", key, len(data)>>10)
		return nil
	}
	return fmt.Errorf("aucune image disponible (%s)", strings.Join(tried, ", "))
}

func (cs *CoverStore) fetch(u string) ([]byte, error) {
	resp, err := cs.client.Get(u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, coverMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > coverMaxBytes {
		return nil, errors.New("image trop grosse")
	}
	if !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return nil, errors.New("ce n'est pas une image")
	}
	return data, nil
}

// copyLocal reprend une image déjà présente sur le disque (cache du client Steam).
func (cs *CoverStore) copyLocal(key, src string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return errors.New("ce n'est pas une image")
	}
	return cs.save(key, data)
}

// Prune supprime les images qui ne correspondent plus à aucun jeu. Les images de
// fiche (hero-, logo-, icon-) suivent la jaquette du jeu.
func (cs *CoverStore) Prune(keep map[string]bool) {
	entries, err := os.ReadDir(cs.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		key := strings.TrimSuffix(name, ".jpg")
		for _, prefix := range []string{"hero-", "logo-", "icon-"} {
			key = strings.TrimPrefix(key, prefix)
		}
		if e.IsDir() || !coverFileRe.MatchString(name) || keep[key] {
			continue
		}
		if err := os.Remove(filepath.Join(cs.dir, name)); err == nil {
			logging.Debug("covers", name, "image d'un jeu disparu supprimée du cache")
		}
	}
}

// ServeHTTP sert uniquement les images du cache, sous /covers/<fichier>.
func (cs *CoverStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/covers/")
	if r.Method != http.MethodGet || !coverFileRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	data, err := os.ReadFile(filepath.Join(cs.dir, name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(data)) // les images Epic peuvent être des PNG
	w.Header().Set("Cache-Control", "no-cache")
	// La page lit les pixels des jaquettes (couleur propre à chaque jeu) : sans cet
	// en-tête, le navigateur l'interdit pour une image venue d'un autre domaine.
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Write(data)
}

// steamLocalCover cherche l'image verticale qu'a déjà le client Steam :
// librarycache\<appid>_library_600x900.jpg (ancien) ou librarycache\<appid>\...\library_600x900.jpg.
func steamLocalCover(steamRoot string, appID int) string {
	return steamLocalImage(steamRoot, appID, "library_600x900",
		"library_600x900_2x.jpg", "library_capsule_2x.jpg", "library_600x900.jpg", "library_capsule.jpg")
}

// steamLocalImage cherche une image du client Steam : librarycache\<appid>_<old>.jpg
// (ancien rangement), ou le premier des noms donnés (par préférence) sous librarycache\<appid>\.
func steamLocalImage(steamRoot string, appID int, old string, names ...string) string {
	if steamRoot == "" || appID == 0 {
		return ""
	}
	cache := filepath.Join(steamRoot, "appcache", "librarycache")
	id := strconv.Itoa(appID)
	for _, ext := range []string{".jpg", ".png"} {
		if p := filepath.Join(cache, id+"_"+old+ext); files.IsFile(p) {
			return p
		}
	}
	best, bestRank := "", 99
	rank := map[string]int{}
	for i, n := range names {
		rank[n] = i
	}
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() {
				if depth < 2 {
					walk(filepath.Join(dir, e.Name()), depth+1)
				}
			} else if r, ok := rank[strings.ToLower(e.Name())]; ok && r < bestRank {
				best, bestRank = filepath.Join(dir, e.Name()), r
			}
		}
	}
	walk(filepath.Join(cache, id), 0)
	return best
}

type steamAssets struct {
	Format           string `json:"asset_url_format"`
	LibraryCapsule2x string `json:"library_capsule_2x"`
	LibraryCapsule   string `json:"library_capsule"`
	Header           string `json:"header"`
	LibraryHero      string `json:"library_hero"`
	LibraryLogo      string `json:"library_logo"`
}

// assetURL : adresse complète d'une image donnée par l'API, vide si elle manque.
func (a steamAssets) assetURL(file string) string {
	if a.Format == "" || file == "" {
		return ""
	}
	return steamAssetBase + strings.ReplaceAll(a.Format, "${FILENAME}", file)
}

// steamImageURLs demande à l'API Steam les adresses exactes des images, par
// lots de 50 jeux, et y ajoute les adresses classiques en dernier recours.
func steamImageURLs(client *http.Client, appIDs []int) map[int][]string {
	out := map[int][]string{}
	for start := 0; start < len(appIDs); start += steamItemsBatch {
		batch := appIDs[start:min(start+steamItemsBatch, len(appIDs))]
		assets, err := steamGetAssets(client, batch)
		if err != nil {
			logging.Warn("covers", "", "adresses des images Steam indisponibles : %v (adresses classiques seulement)", err)
		}
		for _, id := range batch {
			var urls []string
			if a, ok := assets[id]; ok && a.Format != "" {
				for _, f := range []string{a.LibraryCapsule2x, a.LibraryCapsule} {
					if f != "" {
						urls = append(urls, steamAssetBase+strings.ReplaceAll(a.Format, "${FILENAME}", f))
					}
				}
			}
			legacy := steamLegacyCDN + strconv.Itoa(id) + "/"
			urls = append(urls, legacy+"library_600x900_2x.jpg", legacy+"library_600x900.jpg")
			// En dernier, l'image horizontale : mieux qu'une carte vide.
			if a, ok := assets[id]; ok && a.Format != "" && a.Header != "" {
				urls = append(urls, steamAssetBase+strings.ReplaceAll(a.Format, "${FILENAME}", a.Header))
			}
			urls = append(urls, legacy+"header.jpg")
			out[id] = urls
		}
	}
	return out
}

func steamGetAssets(client *http.Client, appIDs []int) (map[int]steamAssets, error) {
	type id struct {
		AppID int `json:"appid"`
	}
	ids := make([]id, len(appIDs))
	for i, a := range appIDs {
		ids[i] = id{a}
	}
	input, _ := json.Marshal(map[string]any{
		"ids":          ids,
		"context":      map[string]string{"language": "english", "country_code": "US"},
		"data_request": map[string]bool{"include_assets": true},
	})
	resp, err := client.Get(steamItemsURL + "?" + url.Values{"input_json": {string(input)}}.Encode())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, ErrRateLimited
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Response struct {
			StoreItems []struct {
				AppID  int         `json:"appid"`
				Assets steamAssets `json:"assets"`
			} `json:"store_items"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, err
	}
	out := map[int]steamAssets{}
	for _, it := range body.Response.StoreItems {
		out[it.AppID] = it.Assets
	}
	return out, nil
}

// FetchCovers met en cache les jaquettes des jeux donnés, et appelle done pour
// chaque image prête. steamRoot sert à reprendre les images du client Steam.
func (cs *CoverStore) FetchCovers(games []game.Game, steamRoot string, done func(g game.Game, key string)) {
	var steamIDs []int
	seenID := map[int]bool{}
	var pendingSteam []game.Game
	for _, g := range games {
		key := CoverKey(g)
		if key == "" || cs.Has(key) || cs.HasFailed(key) {
			continue
		}
		switch {
		case g.SteamAppID != 0:
			if local := steamLocalCover(steamRoot, g.SteamAppID); local != "" {
				if err := cs.copyLocal(key, local); err == nil {
					logging.Debug("covers", local, "%q : image reprise du cache du client Steam", g.Name)
					done(g, key)
					continue
				}
			}
			pendingSteam = append(pendingSteam, g)
			if !seenID[g.SteamAppID] {
				seenID[g.SteamAppID] = true
				steamIDs = append(steamIDs, g.SteamAppID)
			}
		default:
			if err := cs.download(key, []string{g.RemoteCover}); err != nil {
				cs.markFailed(key)
				logging.Warn("covers", g.RemoteCover, "%q : %v", g.Name, err)
				continue
			}
			done(g, key)
		}
	}
	if len(pendingSteam) == 0 {
		return
	}

	urls := steamImageURLs(cs.client, steamIDs)
	for _, g := range pendingSteam {
		key := CoverKey(g)
		if cs.Has(key) {
			done(g, key) // même jeu Steam déjà téléchargé pour un autre jeu
			continue
		}
		if err := cs.download(key, urls[g.SteamAppID]); err != nil {
			cs.markFailed(key)
			logging.Warn("covers", "", "%q (jeu Steam %d) : %v", g.Name, g.SteamAppID, err)
			continue
		}
		logging.Info("covers", "", "%q : jaquette téléchargée (jeu Steam %d)", g.Name, g.SteamAppID)
		done(g, key)
	}
}
