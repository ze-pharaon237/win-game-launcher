package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// Jeux Windows : jeux du Microsoft Store et de l'appli Xbox, ajoutés à la main
// dans les paramètres par leur AppId (Application User Model ID), de la forme
// <paquet>_<éditeur>!<appli>, par exemple ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game.
//
// - Lancement : explorer.exe shell:AppsFolder\<AppId>, comme depuis le menu Démarrer.
// - Nom, jaquette et fiche : catalogue du Microsoft Store (displaycatalog), sans
//   compte, retrouvé par le nom de paquet (la partie avant « ! »). Gardé dans
//   details.json, comme les fiches Steam.
// - Dossier d'installation : demandé à Windows (scan_windows.go), s'il le donne.

var storeLookupURL = "https://displaycatalog.mp.microsoft.com/v7.0/products/lookup"

// appIDRe : nom de paquet (lettres, chiffres, points, tirets), « _ », identifiant
// d'éditeur (13 caractères), « ! », identifiant de l'appli dans le paquet. Rien
// d'autre ne passe : l'AppId finit sur la ligne de commande d'explorer.exe.
var appIDRe = regexp.MustCompile(`^([A-Za-z0-9.\-]{2,50}_[A-Za-z0-9]{13})!([A-Za-z0-9._\-]{1,64})$`)

func validAppID(id string) bool { return appIDRe.MatchString(id) }

// cleanAppID nettoie un AppId collé : espaces, guillemets, et le préfixe
// « shell:AppsFolder\ » d'un raccourci.
func cleanAppID(id string) string {
	id = strings.Trim(strings.TrimSpace(id), `"'`)
	id = strings.TrimSpace(id)
	if strings.HasPrefix(strings.ToLower(id), "shell:") {
		if i := strings.LastIndexAny(id, `\/`); i >= 0 {
			id = id[i+1:]
		}
	}
	return id
}

func cleanAppIDList(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range list {
		id = cleanAppID(id)
		if id == "" || seen[strings.ToLower(id)] {
			continue
		}
		seen[strings.ToLower(id)] = true
		out = append(out, id)
	}
	return out
}

func invalidAppIDs(list []string) []string {
	bad := []string{}
	for _, id := range list {
		if !validAppID(id) {
			bad = append(bad, id)
		}
	}
	return bad
}

// packageFamily : la partie de l'AppId avant « ! » (nom de famille du paquet).
func packageFamily(appID string) string {
	family, _, _ := strings.Cut(appID, "!")
	return family
}

// appIDName : nom provisoire tiré de l'AppId, en attendant le Store.
// « ROBLOXCorporation.RobloxGDK_…!Game » -> « Roblox GDK ».
func appIDName(appID string) string {
	pkg := packageFamily(appID)
	if i := strings.LastIndex(pkg, "_"); i > 0 {
		pkg = pkg[:i]
	}
	last := pkg
	if i := strings.LastIndex(pkg, "."); i >= 0 {
		last = pkg[i+1:]
	}
	// « Microsoft.624F8B84B80 » : la fin n'est qu'un code, on garde le nom entier.
	if last == "" || strings.Trim(last, "0123456789ABCDEF") == "" {
		return pkg
	}
	return splitCamel(last)
}

// storeProduct : ce que le Microsoft Store dit d'un jeu, tel que mis en cache.
type storeProduct struct {
	Found       bool      `json:"found"`
	Checked     time.Time `json:"checked"`
	ProductID   string    `json:"productId,omitempty"`
	Title       string    `json:"title,omitempty"`
	Description string    `json:"description,omitempty"`
	Developer   string    `json:"developer,omitempty"`
	Publisher   string    `json:"publisher,omitempty"`
	Genres      []string  `json:"genres,omitempty"`
	Released    string    `json:"released,omitempty"` // « 11 sept. 2025 », comme le Steam Store
	Cover       string    `json:"cover,omitempty"`    // image verticale (Poster), sinon carrée (BoxArt)
	Hero        string    `json:"hero,omitempty"`     // grande image de fond
	Icon        string    `json:"icon,omitempty"`     // icône carrée de l'appli (« Logo » pour le Store)
}

// Catégories du Store, en anglais quel que soit la langue demandée.
var storeGenres = map[string]string{
	"Action & adventure": "Action et aventure", "Card & board": "Cartes et plateau", "Casino": "Casino",
	"Classics": "Classiques", "Educational": "Éducatif", "Family & kids": "Famille et enfants",
	"Kids & family": "Famille et enfants", "Fighting": "Combat", "Multi-Player Online Battle Arena": "MOBA",
	"Music": "Musique", "Platformer": "Plateforme", "Puzzle & trivia": "Réflexion et quiz",
	"Racing & flying": "Course et pilotage", "Role playing": "Jeu de rôle", "Shooter": "Tir",
	"Simulation": "Simulation", "Sports": "Sport", "Strategy": "Stratégie", "Word": "Lettres",
}

var frenchMonths = []string{"janv.", "févr.", "mars", "avr.", "mai", "juin", "juil.", "août", "sept.", "oct.", "nov.", "déc."}

// storeDate : « 2025-09-11T17:00:00.0000000Z » -> « 11 sept. 2025 ». Le Store met
// parfois une date bidon (année 1 ou 1753) : ignorée.
func storeDate(s string) string {
	if len(s) < 10 {
		return ""
	}
	t, err := time.Parse("2006-01-02", s[:10])
	if err != nil || t.Year() < 1980 {
		return ""
	}
	return fmt.Sprintf("%d %s %d", t.Day(), frenchMonths[t.Month()-1], t.Year())
}

// storeTitleSuffix : « Roblox - Windows », « Minecraft for Windows » -> sans la plateforme.
var storeTitleSuffix = regexp.MustCompile(`(?i)\s*(?:[-–:]\s*(?:pc|windows)(?:\s+1[01])?|\((?:pc|windows)(?:\s+1[01])?\)|\s(?:for|pour)\s+windows(?:\s+1[01])?)$`)

func storeTitle(t string) string {
	if c := strings.TrimSpace(storeTitleSuffix.ReplaceAllString(t, "")); c != "" {
		return c
	}
	return strings.TrimSpace(t)
}

// storeImage : adresse complète (le Store les donne sans « https: »), réduite
// par le serveur d'images à la largeur demandée (0 = taille d'origine).
func storeImage(uri string, width int) string {
	switch {
	case uri == "":
		return ""
	case strings.HasPrefix(uri, "//"):
		uri = "https:" + uri
	case !strings.HasPrefix(uri, "https://"):
		return ""
	}
	if width > 0 && !strings.Contains(uri, "?") {
		uri += fmt.Sprintf("?w=%d", width)
	}
	return uri
}

// parseStoreLookup lit la réponse de displaycatalog. Found vaut false si le
// Store ne connaît pas ce paquet (liste vide).
func parseStoreLookup(data []byte) (storeProduct, error) {
	var body struct {
		Products []struct {
			ProductID           string `json:"ProductId"`
			LocalizedProperties []struct {
				ProductTitle       string `json:"ProductTitle"`
				ProductDescription string `json:"ProductDescription"`
				ShortDescription   string `json:"ShortDescription"`
				DeveloperName      string `json:"DeveloperName"`
				PublisherName      string `json:"PublisherName"`
				Images             []struct {
					ImagePurpose string `json:"ImagePurpose"`
					URI          string `json:"Uri"`
				} `json:"Images"`
			} `json:"LocalizedProperties"`
			MarketProperties []struct {
				OriginalReleaseDate string `json:"OriginalReleaseDate"`
			} `json:"MarketProperties"`
			Properties struct {
				Category   string   `json:"Category"`
				Categories []string `json:"Categories"`
			} `json:"Properties"`
		} `json:"Products"`
	}
	if err := json.Unmarshal(trimBOM(data), &body); err != nil {
		return storeProduct{}, err
	}
	p := storeProduct{Checked: time.Now()}
	if len(body.Products) == 0 || len(body.Products[0].LocalizedProperties) == 0 {
		return p, nil
	}
	prod := body.Products[0]
	lp := prod.LocalizedProperties[0]
	p.Found = true
	p.ProductID = prod.ProductID
	p.Title = strings.TrimSpace(lp.ProductTitle)
	p.Description = plainText(lp.ShortDescription)
	if p.Description == "" {
		p.Description = plainText(lp.ProductDescription)
	}
	p.Developer = strings.TrimSpace(lp.DeveloperName)
	p.Publisher = strings.TrimSpace(lp.PublisherName)
	if len(prod.MarketProperties) > 0 {
		p.Released = storeDate(prod.MarketProperties[0].OriginalReleaseDate)
	}
	cats := prod.Properties.Categories
	if len(cats) == 0 && prod.Properties.Category != "" {
		cats = []string{prod.Properties.Category}
	}
	for _, c := range cats {
		if fr, ok := storeGenres[c]; ok && !contains(p.Genres, fr) {
			p.Genres = append(p.Genres, fr)
		}
	}
	images := map[string]string{}
	for _, img := range lp.Images {
		if _, seen := images[img.ImagePurpose]; !seen && img.URI != "" {
			images[img.ImagePurpose] = img.URI
		}
	}
	first := func(width int, purposes ...string) string {
		for _, pu := range purposes {
			if u := storeImage(images[pu], width); u != "" {
				return u
			}
		}
		return ""
	}
	p.Cover = first(600, "Poster", "BoxArt", "FeaturePromotionalSquareArt")
	p.Hero = first(1920, "SuperHeroArt", "TitledHeroArt", "Hero", "Screenshot")
	p.Icon = first(0, "Logo", "Tile")
	return p, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// fetchStoreProduct demande au Microsoft Store la fiche d'un paquet, en français.
func fetchStoreProduct(client *http.Client, family string) (storeProduct, error) {
	q := url.Values{
		"alternateId": {"PackageFamilyName"}, "value": {family},
		"market": {"FR"}, "languages": {"fr-FR"}, "fieldsTemplate": {"details"},
	}
	resp, err := client.Get(storeLookupURL + "?" + q.Encode())
	if err != nil {
		return storeProduct{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return storeProduct{}, fmt.Errorf("Microsoft Store : HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return storeProduct{}, err
	}
	return parseStoreLookup(data)
}

// storeProduct renvoie la fiche du Store d'un paquet : celle du cache, ou une
// nouvelle si elle manque ou est périmée. fetched indique qu'elle vient d'être
// demandée au Store. En cas d'erreur réseau, la fiche en cache (même périmée) est gardée.
func (c *detailsCache) storeProduct(client *http.Client, family string) (p storeProduct, fetched bool) {
	p, stale := c.getStore(family, time.Now())
	if !stale {
		return p, false
	}
	fresh, err := fetchStoreProduct(client, family)
	if err != nil {
		logWarn("store", "", "%s : Microsoft Store injoignable : %v", family, err)
		return p, false
	}
	c.putStore(family, fresh)
	if fresh.Found {
		logInfo("store", "", "%s : fiche du Microsoft Store téléchargée (%q, %s)", family, fresh.Title, fresh.ProductID)
	} else {
		logWarn("store", "", "%s : inconnu du Microsoft Store (pas de nom ni de jaquette)", family)
	}
	return fresh, true
}

// scanWindows crée les jeux Windows des AppId configurés. Le nom et la jaquette
// viennent de la fiche du Store en cache (env.Store) ; le dossier, de Windows
// (env.PackageDirs). Un jeu dont Windows ne trouve pas le paquet reste affiché :
// il a été ajouté à la main.
func scanWindows(apps []string, env scanEnv) []Game {
	var games []Game
	for _, id := range apps {
		if !validAppID(id) {
			logWarn("windows", "", "AppId invalide, ignoré : %q", id)
			continue
		}
		family := strings.ToLower(packageFamily(id))
		g := Game{
			ID:         "windows:" + strings.ToLower(id),
			Name:       appIDName(id),
			Source:     "windows",
			AppID:      id,
			InstallDir: env.PackageDirs[family],
			LaunchURL:  `shell:AppsFolder\` + id,
		}
		if p, ok := env.Store[family]; ok {
			g.Store = &p
			if p.Found {
				if p.Title != "" {
					g.Name = storeTitle(p.Title)
				}
				g.RemoteCover = p.Cover
				if g.RemoteCover == "" {
					g.RemoteCover = p.Hero // pas d'image verticale : l'image large, affichée en entier
				}
			}
		}
		games = append(games, g)
	}
	return games
}
