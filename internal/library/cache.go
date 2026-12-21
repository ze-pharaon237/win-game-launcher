package library

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
)

// Liste du dernier scan, gardée dans games.json à côté de l'exe : affichée dès le démarrage,
// avant que le scan suivant (en arrière-plan) la remplace. Elle garde tout ce qu'il faut pour
// lancer un jeu, ouvrir sa fiche et retrouver sa jaquette en cache, mais pas l'adresse de la
// jaquette : le serveur local change de port à chaque démarrage.

// cacheFormat change quand le contenu de games.json change de sens : une autre valeur est ignorée.
const cacheFormat = 1

type cacheFile struct {
	Format int          `json:"format"`
	Games  []cachedGame `json:"games"`
}

// cachedGame : un jeu, avec les champs que game.Game ne donne pas à la page (json:"-").
type cachedGame struct {
	game.Game
	LaunchURL   string                `json:"launchUrl,omitempty"`
	SteamAppID  int                   `json:"steamAppId,omitempty"`
	RemoteCover string                `json:"remoteCover,omitempty"`
	Epic        *game.EpicCatalogItem `json:"epic,omitempty"`
	Store       *game.StoreProduct    `json:"store,omitempty"`
}

// EncodeCache prépare le contenu de games.json pour la liste games.
func EncodeCache(games []game.Game) ([]byte, error) {
	out := cacheFile{Format: cacheFormat, Games: make([]cachedGame, len(games))}
	for i, g := range games {
		c := cachedGame{Game: g, LaunchURL: g.LaunchURL, SteamAppID: g.SteamAppID, RemoteCover: g.RemoteCover, Epic: g.Epic, Store: g.Store}
		c.Cover = ""
		out.Games[i] = c
	}
	return json.Marshal(out)
}

// SaveCache écrit data (EncodeCache) dans path, par un fichier temporaire renommé ensuite.
func SaveCache(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// LoadCache lit games.json. Les corrections qui ne relancent pas de scan (favori, date du
// dernier lancement) ont pu changer depuis : elles sont reprises de s. Pas de fichier : liste
// vide, sans erreur.
func LoadCache(path string, s config.Settings) ([]game.Game, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f cacheFile
	if err := json.NewDecoder(bytes.NewReader(files.TrimBOM(data))).Decode(&f); err != nil {
		return nil, err
	}
	if f.Format != cacheFormat {
		return nil, fmt.Errorf("format %d inconnu (attendu : %d)", f.Format, cacheFormat)
	}
	games := make([]game.Game, 0, len(f.Games))
	for _, c := range f.Games {
		g := c.Game
		if g.ID == "" {
			continue
		}
		g.LaunchURL, g.SteamAppID, g.RemoteCover, g.Epic, g.Store = c.LaunchURL, c.SteamAppID, c.RemoteCover, c.Epic, c.Store
		g.Cover = ""
		g.Favorite = overrideFor(s, g).Favorite
		g.LastPlayed = s.Played[g.ID]
		games = append(games, g)
	}
	return games, nil
}
