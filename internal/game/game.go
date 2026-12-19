// Package game décrit un jeu installé, quelle que soit sa boutique d'origine,
// et ce que les sources de jeux savent de lui.
package game

import "time"

// Game est un jeu installé, quelle que soit sa boutique d'origine.
type Game struct {
	ID          string           `json:"id"`          // ex. "steam:570", "epic:Dill", "ubisoft:635", "windows:<appid>", "dir:d:\jeux\celeste"
	Name        string           `json:"name"`        // nom affiché (éventuellement renommé)
	DefaultName string           `json:"defaultName"` // nom détecté, avant renommage
	Source      string           `json:"source"`      // "steam", "epic", "ubisoft", "battlenet", "windows" ou "other"
	Label       string           `json:"label"`       // étiquette et onglet : nom du launcher, ou du dossier configuré pour "other"
	Cover       string           `json:"cover"`       // adresse de la jaquette en cache local ; vide tant qu'elle n'est pas téléchargée
	InstallDir  string           `json:"installDir"`
	Exe         string           `json:"exe"`             // exécutable lancé directement ; vide si lancé par une boutique
	Hidden      bool             `json:"hidden"`          // masqué par l'utilisateur
	Favorite    bool             `json:"favorite"`        // favori : affiché en tête de liste
	InstalledAt int64            `json:"installedAt"`     // date de création du dossier du jeu (secondes Unix), 0 si inconnue
	LastPlayed  int64            `json:"lastPlayed"`      // dernier lancement depuis l'appli (secondes Unix), 0 si jamais
	AppID       string           `json:"appId,omitempty"` // jeu Windows : AppId (AUMID) lancé par explorer.exe shell:AppsFolder\…
	LaunchURL   string           `json:"-"`               // steam://, com.epicgames.launcher://, uplay://, shell:AppsFolder\…
	SteamAppID  int              `json:"-"`               // jeu Steam dont on prend la jaquette (Steam, ou trouvé par son nom)
	RemoteCover string           `json:"-"`               // adresse d'origine de la jaquette (cache du catalogue Epic)
	Epic        *EpicCatalogItem `json:"-"`               // textes et images du catalogue Epic, pour la fiche
	Store       *StoreProduct    `json:"-"`               // jeu Windows : fiche du Microsoft Store en cache, nil si jamais demandée
}

// Direct indique que le jeu est lancé par son .exe et pas par une boutique.
func (g Game) Direct() bool { return g.LaunchURL == "" }

// Install est un jeu déclaré dans le registre par Ubisoft Connect ou Battle.net.
type Install struct {
	ID   string // identifiant Ubisoft (vide pour Battle.net)
	Name string
	Dir  string
}

// EpicCatalogItem : ce que le catalogue du launcher Epic sait d'un produit.
type EpicCatalogItem struct {
	Title       string
	Cover       string
	Hero        string // image large, pour le fond de la fiche
	Logo        string
	Description string
	Developer   string
}

// StoreProduct : ce que le Microsoft Store dit d'un jeu, tel que mis en cache.
type StoreProduct struct {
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
