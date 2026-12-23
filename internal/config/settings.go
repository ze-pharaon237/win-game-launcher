// Package config lit et enregistre les réglages de l'appli (settings.json) :
// sources de jeux, effets, raccourcis, système, journal, corrections faites à la main.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gamelauncher/internal/files"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/sources/msstore"
)

// Settings est enregistré dans settings.json, à côté de ngblays-game-launcher.exe.
type Settings struct {
	Steam     SteamSettings       `json:"steam"`
	Epic      EpicSettings        `json:"epic"`
	Ubisoft   StoreSettings       `json:"ubisoft"`
	BattleNet StoreSettings       `json:"battlenet"`
	Windows   WindowsSettings     `json:"windows"`
	Other     OtherSettings       `json:"other"`
	Launch    LaunchSettings      `json:"launch"`
	System    SystemSettings      `json:"system"`
	Effects   EffectsSettings     `json:"effects"`
	Shortcuts ShortcutSettings    `json:"shortcuts"`
	Gamepad   GamepadSettings     `json:"gamepad"`
	Covers    CoverSettings       `json:"covers"`
	Log       LogSettings         `json:"log"`
	Updates   UpdateSettings      `json:"updates"`
	Display   DisplaySettings     `json:"display"`
	Overrides map[string]Override `json:"overrides,omitempty"`
	Played    map[string]int64    `json:"played,omitempty"` // dernier lancement de chaque jeu (secondes Unix)
}

type SteamSettings struct {
	Enabled   bool     `json:"enabled"`
	Path      string   `json:"path"`      // vide = détection automatique (registre)
	Libraries []string `json:"libraries"` // bibliothèques en plus de celles connues de Steam
}

type EpicSettings struct {
	Enabled bool     `json:"enabled"`
	DataDir string   `json:"dataDir"` // données du launcher Epic (nouveau ou ancien format) ; vide = détection automatique
	Folders []string `json:"folders"` // dossiers contenant des jeux Epic
}

// StoreSettings sert à Ubisoft Connect et Battle.net.
type StoreSettings struct {
	Enabled  bool     `json:"enabled"`
	Registry bool     `json:"registry"` // chercher aussi les jeux déclarés dans le registre
	Folders  []string `json:"folders"`  // dossiers contenant des jeux de ce launcher
}

// WindowsSettings : jeux du Microsoft Store et de l'appli Xbox, ajoutés par leur AppId.
type WindowsSettings struct {
	Enabled bool     `json:"enabled"`
	Apps    []string `json:"apps"` // AppId (AUMID) : <paquet>_<éditeur>!<appli>
}

// LaunchSettings : ce que fait la fenêtre quand un jeu est lancé.
type LaunchSettings struct {
	Minimize bool `json:"minimize"` // réduire la fenêtre, comme le launcher Epic
}

// SystemSettings : zone de notification, démarrage avec Windows, mise en veille.
type SystemSettings struct {
	Tray           bool `json:"tray"`           // icône à côté de l'horloge
	CloseToTray    bool `json:"closeToTray"`    // le bouton × cache la fenêtre (avec l'icône)
	MinimizeToTray bool `json:"minimizeToTray"` // le bouton — cache la fenêtre (avec l'icône)
	Autostart      bool `json:"autostart"`      // lancée à l'ouverture de session
	StartHidden    bool `json:"startHidden"`    // lancée avec Windows : sans ouvrir la fenêtre
	KeepAwake      bool `json:"keepAwake"`      // pas de mise en veille en mode console
	KeepScreenOn   bool `json:"keepScreenOn"`   // écran allumé aussi, en mode console
	WatchGames     bool `json:"watchGames"`     // nouveaux jeux ajoutés tout seuls (dossiers et launchers surveillés)
}

// UpdateSettings : recherche d'une nouvelle version (releases GitHub du dépôt).
type UpdateSettings struct {
	Auto      bool   `json:"auto"`                // vérifier sans qu'on le demande
	When      string `json:"when"`                // intervalle : startup (à chaque démarrage), 1h, 6h, daily (une fois par jour)
	Action    string `json:"action"`              // notify (prévenir) ou download (télécharger, sans installer)
	LastCheck int64  `json:"lastCheck,omitempty"` // dernière vérification réussie (secondes Unix), notée par l'appli
}

var (
	updateWhen    = map[string]bool{"startup": true, "1h": true, "6h": true, "daily": true}
	updateActions = map[string]bool{"notify": true, "download": true}
)

// Interval : temps entre deux vérifications automatiques ; 0 pour « à chaque démarrage ».
func (u UpdateSettings) Interval() time.Duration {
	switch u.When {
	case "1h":
		return time.Hour
	case "6h":
		return 6 * time.Hour
	case "daily":
		return 24 * time.Hour
	}
	return 0
}

// GamepadSettings : bouton Xbox de la manette (le bouton rond lumineux), lu même quand la
// fenêtre est cachée ou qu'un jeu est au premier plan. Désactivé par défaut : la Xbox Game Bar
// et Steam s'en servent aussi.
type GamepadSettings struct {
	Toggle  bool   `json:"toggle"`  // afficher ou réduire la fenêtre
	Trigger string `json:"trigger"` // press (un appui) ou hold (un maintien)
	HoldMs  int    `json:"holdMs"`  // durée du maintien, en millisecondes (une valeur de gamepadHolds)
}

var (
	gamepadTriggers = map[string]bool{"press": true, "hold": true}
	gamepadHolds    = map[int]bool{500: true, 1000: true, 1500: true, 2000: true, 3000: true}
)

const gamepadHoldDefault = 1000

// Hold : durée pendant laquelle garder le bouton enfoncé ; 0 pour un simple appui.
func (g GamepadSettings) Hold() time.Duration {
	if g.Trigger != "hold" {
		return 0
	}
	return time.Duration(g.HoldMs) * time.Millisecond
}

// EffectsSettings : effets visuels de l'interface, chacun désactivable.
type EffectsSettings struct {
	LaunchAnimation bool `json:"launchAnimation"` // jaquette et titre en grand au lancement d'un jeu
	GameColor       bool `json:"gameColor"`       // couleur tirée de la jaquette : halo, fiche, mode console
	Tilt            bool `json:"tilt"`            // jaquettes en relief au survol
	Cascade         bool `json:"cascade"`         // apparition en cascade des jaquettes
	ConsoleMotion   bool `json:"consoleMotion"`   // fond qui bouge lentement en mode console
	Recent          bool `json:"recent"`          // rangée « Récemment lancés » en tête de la bibliothèque

	// Mode console : forme de la bande (une seule à la fois) et effets qui s'y ajoutent.
	ConsoleShape  string `json:"consoleShape"`  // flat (plate), arc, carousel (carrousel 3D)
	Wave          bool   `json:"wave"`          // vague autour du jeu sélectionné (pas avec le carrousel 3D)
	DepthOfField  bool   `json:"depthOfField"`  // jeux éloignés de la sélection flous et sombres
	Inertia       bool   `json:"inertia"`       // la bande dépasse un peu puis revient ; accélère quand on maintient
	MotionBlur    bool   `json:"motionBlur"`    // flou pendant un défilement rapide (avec l'inertie)
	DirectionalBg bool   `json:"directionalBg"` // fond et fiche glissent dans le sens du déplacement
	Reflection    bool   `json:"reflection"`
	Scale         int    `json:"scale"`         // agrandissement du jeu sélectionné, en % (0 à 50)
	NeighborScale int    `json:"neighborScale"` // agrandissement des voisins, en % de celui du jeu sélectionné, à chaque rang (0 à 90)
	Lift          int    `json:"lift"`          // surélévation du jeu sélectionné, en % de la hauteur d'une jaquette (0 à 40)    // reflet des jaquettes sur un sol brillant
}

var consoleShapes = map[string]bool{"flat": true, "arc": true, "carousel": true}

const (
	liftDefault          = 24
	liftMax              = 40
	scaleDefault         = 20
	scaleMax             = 50
	neighborScaleDefault = 45
	neighborScaleMax     = 90
)

type OtherSettings struct {
	Folders []string `json:"folders"` // chaque sous-dossier est un jeu
}

type CoverSettings struct {
	SteamSearch bool `json:"steamSearch"` // chercher les jaquettes manquantes sur le Steam Store
}

type LogSettings struct {
	Dir   string `json:"dir"`   // vide = sous-dossier logs\ du dossier de ngblays-game-launcher.exe
	Level string `json:"level"` // debug, info, warn, error
}

// DisplaySettings : présentation de la bibliothèque, réglée depuis sa barre d'outils.
type DisplaySettings struct {
	View       string `json:"view"`       // "grid" (jaquettes) ou "list"
	CardSize   int    `json:"cardSize"`   // largeur minimale d'une jaquette, en pixels
	Sort       string `json:"sort"`       // name, name-desc, source, installed, played
	Fullscreen bool   `json:"fullscreen"` // rouvrir l'appli en plein écran
}

const (
	cardSizeMin     = 120
	cardSizeMax     = 480
	cardSizeDefault = 170
)

var displayViews = map[string]bool{"grid": true, "list": true}
var displaySorts = map[string]bool{"name": true, "name-desc": true, "source": true, "installed": true, "played": true}

// Normalized remplace les valeurs inconnues par celles par défaut.
func (d DisplaySettings) Normalized() DisplaySettings {
	if !displayViews[d.View] {
		d.View = "grid"
	}
	if !displaySorts[d.Sort] {
		d.Sort = "name"
	}
	switch {
	case d.CardSize == 0:
		d.CardSize = cardSizeDefault
	case d.CardSize < cardSizeMin:
		d.CardSize = cardSizeMin
	case d.CardSize > cardSizeMax:
		d.CardSize = cardSizeMax
	}
	return d
}

// Override contient les corrections faites à la main sur un jeu.
type Override struct {
	Name     string `json:"name,omitempty"`
	Exe      string `json:"exe,omitempty"` // relatif au dossier du jeu
	Hidden   bool   `json:"hidden,omitempty"`
	Favorite bool   `json:"favorite,omitempty"`
}

func (o Override) Empty() bool { return o == Override{} }

func Defaults() Settings {
	return Settings{
		Steam:     SteamSettings{Enabled: true},
		Epic:      EpicSettings{Enabled: true},
		Ubisoft:   StoreSettings{Enabled: true, Registry: true},
		BattleNet: StoreSettings{Enabled: true, Registry: true},
		Windows:   WindowsSettings{Enabled: true},
		Launch:    LaunchSettings{Minimize: true},
		System:    SystemSettings{Tray: true, StartHidden: true, KeepAwake: true, KeepScreenOn: true, WatchGames: true},
		Effects: EffectsSettings{LaunchAnimation: true, GameColor: true, Tilt: true, Cascade: true,
			ConsoleMotion: true, Recent: true, ConsoleShape: "flat", Wave: true, DepthOfField: true,
			Inertia: true, DirectionalBg: true, Reflection: true, Lift: liftDefault,
			Scale: scaleDefault, NeighborScale: neighborScaleDefault},
		Shortcuts: defaultShortcuts(),
		Gamepad:   GamepadSettings{Trigger: "press", HoldMs: gamepadHoldDefault},
		Covers:    CoverSettings{SteamSearch: true},
		Log:       LogSettings{Level: "info"},
		Updates:   UpdateSettings{Auto: true, When: "daily", Action: "notify"},
		Display:   DisplaySettings{}.Normalized(),
	}
}

// Ancien format (versions précédentes), repris au chargement.
type legacySettings struct {
	SteamPath      string   `json:"steamPath"`
	SteamLibraries []string `json:"steamLibraries"`
	EpicFolders    []string `json:"epicFolders"`
	GameFolders    []string `json:"gameFolders"`
}

// Load part des valeurs par défaut : une clé absente du fichier garde
// sa valeur par défaut.
func Load(path string) (Settings, error) {
	s := Defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	data = files.TrimBOM(data)
	if err := json.Unmarshal(data, &s); err != nil {
		return Defaults(), err
	}
	s.Display = s.Display.Normalized()
	var old legacySettings
	if json.Unmarshal(data, &old) == nil {
		if s.Steam.Path == "" {
			s.Steam.Path = old.SteamPath
		}
		if len(s.Steam.Libraries) == 0 {
			s.Steam.Libraries = old.SteamLibraries
		}
		if len(s.Epic.Folders) == 0 {
			s.Epic.Folders = old.EpicFolders
		}
		if len(s.Other.Folders) == 0 {
			s.Other.Folders = old.GameFolders
		}
	}
	return s, nil
}

// Save écrit dans un fichier temporaire puis le renomme, pour ne jamais
// laisser un settings.json à moitié écrit.
func Save(path string, s Settings) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// cleanPath nettoie un chemin saisi ou collé. « Copier en tant que chemin »
// de l'Explorateur ajoute des guillemets.
func cleanPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"'`)
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	return filepath.Clean(p)
}

func cleanPathList(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, p := range list {
		p = cleanPath(p)
		if p == "" || seen[files.PathKey(p)] {
			continue
		}
		seen[files.PathKey(p)] = true
		out = append(out, p)
	}
	return out
}

// Normalized renvoie une copie aux chemins nettoyés.
func (s Settings) Normalized() Settings {
	s.Steam.Path = cleanPath(s.Steam.Path)
	s.Steam.Libraries = cleanPathList(s.Steam.Libraries)
	s.Epic.DataDir = cleanPath(s.Epic.DataDir)
	s.Epic.Folders = cleanPathList(s.Epic.Folders)
	s.Ubisoft.Folders = cleanPathList(s.Ubisoft.Folders)
	s.BattleNet.Folders = cleanPathList(s.BattleNet.Folders)
	s.Windows.Apps = msstore.CleanAppIDList(s.Windows.Apps)
	s.Other.Folders = cleanPathList(s.Other.Folders)
	s.Log.Dir = cleanPath(s.Log.Dir)
	if !logging.ValidLevel(s.Log.Level) {
		s.Log.Level = "info"
	}
	s.Display = s.Display.Normalized()
	if !consoleShapes[s.Effects.ConsoleShape] {
		s.Effects.ConsoleShape = "flat"
	}
	s.Effects.Lift = max(0, min(liftMax, s.Effects.Lift))
	s.Effects.Scale = max(0, min(scaleMax, s.Effects.Scale))
	s.Effects.NeighborScale = max(0, min(neighborScaleMax, s.Effects.NeighborScale))
	s.Shortcuts = s.Shortcuts.Normalized()
	if !gamepadTriggers[s.Gamepad.Trigger] {
		s.Gamepad.Trigger = "press"
	}
	if !gamepadHolds[s.Gamepad.HoldMs] {
		s.Gamepad.HoldMs = gamepadHoldDefault
	}
	if !updateWhen[s.Updates.When] {
		s.Updates.When = "daily"
	}
	if !updateActions[s.Updates.Action] {
		s.Updates.Action = "notify"
	}
	return s
}

// MissingFolders liste les dossiers configurés introuvables, pour avertir.
func (s Settings) MissingFolders() []string {
	var all []string
	for _, p := range []string{s.Steam.Path, s.Epic.DataDir} {
		if p != "" {
			all = append(all, p)
		}
	}
	all = append(all, s.Steam.Libraries...)
	all = append(all, s.Epic.Folders...)
	all = append(all, s.Ubisoft.Folders...)
	all = append(all, s.BattleNet.Folders...)
	all = append(all, s.Other.Folders...)
	missing := []string{}
	for _, p := range all {
		if !files.IsDir(p) {
			missing = append(missing, p)
		}
	}
	return missing
}
