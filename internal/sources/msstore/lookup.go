package msstore

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
)

// Fiche d'un jeu dans le catalogue du Microsoft Store (displaycatalog) : sans
// compte, retrouvée par le nom de famille du paquet.

// LookupURL : adresse du catalogue (remplacée dans les tests).
var LookupURL = "https://displaycatalog.mp.microsoft.com/v7.0/products/lookup"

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
func parseStoreLookup(data []byte) (game.StoreProduct, error) {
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
	if err := json.Unmarshal(files.TrimBOM(data), &body); err != nil {
		return game.StoreProduct{}, err
	}
	p := game.StoreProduct{Checked: time.Now()}
	if len(body.Products) == 0 || len(body.Products[0].LocalizedProperties) == 0 {
		return p, nil
	}
	prod := body.Products[0]
	lp := prod.LocalizedProperties[0]
	p.Found = true
	p.ProductID = prod.ProductID
	p.Title = strings.TrimSpace(lp.ProductTitle)
	p.Description = game.PlainText(lp.ShortDescription)
	if p.Description == "" {
		p.Description = game.PlainText(lp.ProductDescription)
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

// Fetch demande au Microsoft Store la fiche d'un paquet, en français.
func Fetch(client *http.Client, family string) (game.StoreProduct, error) {
	q := url.Values{
		"alternateId": {"PackageFamilyName"}, "value": {family},
		"market": {"FR"}, "languages": {"fr-FR"}, "fieldsTemplate": {"details"},
	}
	resp, err := client.Get(LookupURL + "?" + q.Encode())
	if err != nil {
		return game.StoreProduct{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return game.StoreProduct{}, fmt.Errorf("Microsoft Store : HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return game.StoreProduct{}, err
	}
	return parseStoreLookup(data)
}
