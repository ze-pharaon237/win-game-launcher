package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/sources/epic"
	"gamelauncher/internal/sources/folders"
	"gamelauncher/internal/sources/msstore"
	"gamelauncher/internal/win"
)

// Fonctions appelées par la page (goLaunch, goSaveSettings…, voir Run) : jeux,
// réglages, corrections faites à la main.

type settingsView struct {
	config.Settings
	SteamDetected   string `json:"steamDetected"`   // chemin de Steam trouvé dans le registre
	EpicDataDefault string `json:"epicDataDefault"` // dossier de données Epic par défaut
	LogDirDefault   string `json:"logDirDefault"`   // sous-dossier logs\ de l'appli
	AppDir          string `json:"appDir"`          // dossier de l'exe (rubrique « À propos »)
	LogFile         string `json:"logFile"`         // fichier du journal de l'heure en cours
	SettingsFile    string `json:"settingsFile"`    // settings.json (rubrique « À propos »)
	// Defaults : valeurs par défaut, pour les boutons « Par défaut » de la page.
	Defaults config.Settings `json:"defaults"`
}

func (a *app) game(id string) (game.Game, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	g, ok := a.games[id]
	if !ok {
		return g, fmt.Errorf("jeu inconnu : %s", id)
	}
	return g, nil
}

// L'interface n'envoie qu'un identifiant : elle ne peut jamais faire ouvrir
// une URL ou un programme arbitraire.
func (a *app) launch(id string) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	win.AllowForeground()
	switch {
	case g.Source == "windows":
		// Comme depuis le menu Démarrer. L'AppId a été vérifié (msstore.ValidAppID) : pas d'espace ni de guillemet.
		if !msstore.ValidAppID(g.AppID) {
			return a.logged(fmt.Errorf("AppId invalide : %s", g.AppID))
		}
		logging.Info("launch", "", "%q par explorer.exe %s", g.Name, g.LaunchURL)
		err = win.ShellRun(win.ExplorerPath(), g.LaunchURL, "")
	case !g.Direct():
		logging.Info("launch", "", "%q par %s", g.Name, g.LaunchURL)
		err = win.ShellOpen(g.LaunchURL, "")
	case !files.IsFile(g.Exe):
		err = fmt.Errorf("exécutable introuvable : %s", g.Exe)
	default:
		logging.Info("launch", g.Exe, "%q", g.Name)
		// Beaucoup de jeux cherchent leurs fichiers à partir du dossier courant.
		err = win.ShellOpen(g.Exe, filepath.Dir(g.Exe))
	}
	if err != nil {
		return a.logged(err)
	}
	// La fenêtre est réduite par l'interface (réglage « Lancement »), après
	// l'animation de lancement : elle ne revient pas d'elle-même à la fin de la
	// partie (il faudrait surveiller le processus).
	a.markPlayed(id)
	a.updateTrayTip()
	return nil
}

// markPlayed note la date du lancement d'un jeu (rangée « Récemment lancés », tri).
func (a *app) markPlayed(id string) {
	now := time.Now().Unix()
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.settings
	played := make(map[string]int64, len(s.Played)+1)
	for k, v := range s.Played {
		played[k] = v
	}
	played[id] = now
	s.Played = played
	if err := config.Save(a.settingsPath, s); err != nil {
		logging.Warn("launch", a.settingsPath, "date du lancement non enregistrée : %v", err)
		return
	}
	a.settings = s
	if g, ok := a.games[id]; ok {
		g.LastPlayed = now
		a.games[id] = g
	}
}

// prefsView : réglages dont l'interface a besoin dès son ouverture.
type prefsView struct {
	Effects   config.EffectsSettings  `json:"effects"`
	Launch    config.LaunchSettings   `json:"launch"`
	Shortcuts config.ShortcutSettings `json:"shortcuts"`
}

func (a *app) getPrefs() prefsView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return prefsView{Effects: a.settings.Effects, Launch: a.settings.Launch, Shortcuts: a.settings.Shortcuts}
}

func (a *app) logged(err error) error {
	if err != nil {
		logging.Error("app", "", "%v", err)
	}
	return err
}

// coverFailed est appelé par l'interface quand une image ne se charge pas.
func (a *app) coverFailed(id, url string, willRetry bool) {
	name := id
	if g, err := a.game(id); err == nil {
		name = g.Name
	}
	next := "aucune autre image : carte avec le nom du jeu"
	if willRetry {
		next = "essai de l'image de secours"
	}
	logging.Warn("covers", url, "%q : image impossible à charger, %s", name, next)
}

func (a *app) openFolder(id string) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	if !files.IsDir(g.InstallDir) {
		return fmt.Errorf("dossier introuvable : %s", g.InstallDir)
	}
	return win.ShellOpen(g.InstallDir, "")
}

// openAppDir ouvre dans l'Explorateur le dossier de l'exe (rubrique « À propos »).
func (a *app) openAppDir() error { return win.ShellOpen(a.exeDir, "") }

// openLog ouvre le journal de l'heure en cours, ou son dossier s'il est vide.
func (a *app) openLog() error {
	p := logging.CurrentPath()
	if files.IsFile(p) {
		return win.ShellOpen(p, "")
	}
	if dir := filepath.Dir(p); files.IsDir(dir) {
		return win.ShellOpen(dir, "")
	}
	return fmt.Errorf("aucun journal pour l'instant (%s)", p)
}

func (a *app) getSettings() settingsView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return settingsView{
		Settings:        a.settings,
		SteamDetected:   win.SteamPath(),
		EpicDataDefault: win.EpicDataDir(epic.IsDataDir),
		LogDirDefault:   a.logDirDefault(),
		AppDir:          a.exeDir,
		LogFile:         logging.CurrentPath(),
		SettingsFile:    a.settingsPath,
		Defaults:        config.Defaults(),
	}
}

// saveSettings enregistre les réglages (les corrections de jeux sont gardées),
// relance le scan et renvoie la liste des dossiers introuvables.
func (a *app) saveSettings(in config.Settings) ([]string, error) {
	s := in.Normalized()
	if bad := msstore.InvalidAppIDs(s.Windows.Apps); len(bad) > 0 {
		return nil, fmt.Errorf("AppId invalide : %s. Forme attendue : Paquet_éditeur!App, "+
			"par exemple ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game (colonne AppID de Get-StartApps)",
			strings.Join(bad, ", "))
	}
	if err := s.Shortcuts.Check(); err != nil {
		return nil, err
	}
	// Raccourci global d'abord : s'il est refusé (déjà pris), rien n'est enregistré.
	if err := a.setShowHotkey(s.Shortcuts.ShowWindow); err != nil {
		return nil, a.logged(err)
	}
	a.mu.Lock()
	s.Overrides = a.settings.Overrides
	s.Played = a.settings.Played
	s.Display = a.settings.Display // réglé depuis la bibliothèque, pas depuis cette page
	if err := config.Save(a.settingsPath, s); err != nil {
		a.mu.Unlock()
		return nil, a.logged(fmt.Errorf("impossible d'enregistrer les paramètres : %v", err))
	}
	a.settings = s
	a.mu.Unlock()

	logging.Setup(s.Log.Dir, a.logDirDefault(), s.Log.Level)
	logging.Info("app", a.settingsPath, "paramètres enregistrés")
	sysErr := a.applySystem()
	a.startScan()
	if sysErr != nil {
		return nil, a.logged(sysErr)
	}
	missing := s.MissingFolders()
	for _, m := range missing {
		logging.Warn("app", m, "dossier configuré introuvable")
	}
	return missing, nil
}

func (a *app) pickFolder(start string) (string, error) {
	return win.PickFolder(a.hwnd(), "Choisis un dossier", start)
}

type exeChoice struct {
	Candidates []folders.ExeCandidate `json:"candidates"`
	Current    string                 `json:"current"` // exe lancé actuellement (chemin complet)
	Custom     string                 `json:"custom"`  // exe choisi à la main, vide = automatique
}

// exeCandidates liste les .exe proposés pour un jeu lancé directement.
func (a *app) exeCandidates(id string) (exeChoice, error) {
	g, err := a.game(id)
	if err != nil {
		return exeChoice{}, err
	}
	ch := exeChoice{Candidates: []folders.ExeCandidate{}, Current: g.Exe}
	if !g.Direct() {
		return ch, nil
	}
	if c := folders.FindExeCandidates(g.InstallDir, g.DefaultName, g.Source == "battlenet"); len(c) > 0 {
		if len(c) > 40 {
			c = c[:40]
		}
		ch.Candidates = c
	}
	a.mu.Lock()
	ch.Custom = a.settings.Overrides[id].Exe
	a.mu.Unlock()
	return ch, nil
}

// editGame enregistre le nom et l'exe choisis pour un jeu. Un nom vide ou
// un exe vide reviennent à la détection automatique.
func (a *app) editGame(id, name, exe string) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == g.DefaultName {
		name = ""
	}
	if exe != "" {
		if !g.Direct() || !filepath.IsLocal(exe) || !strings.EqualFold(filepath.Ext(exe), ".exe") ||
			!files.IsFile(filepath.Join(g.InstallDir, exe)) {
			return fmt.Errorf("exécutable invalide : %s", exe)
		}
	}
	logging.Info("app", g.InstallDir, "jeu %q modifié : nom=%q exe=%q", g.DefaultName, name, exe)
	return a.updateOverride(id, func(o *config.Override) { o.Name, o.Exe = name, exe })
}

func (a *app) setHidden(id string, hidden bool) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	logging.Info("app", "", "jeu %q masqué=%v", g.Name, hidden)
	return a.updateOverride(id, func(o *config.Override) { o.Hidden = hidden })
}

// setFavorite ajoute ou retire un jeu des favoris, sans relancer le scan.
func (a *app) setFavorite(id string, favorite bool) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	logging.Info("app", "", "jeu %q favori=%v", g.Name, favorite)
	return a.saveOverride(id, func(o *config.Override) { o.Favorite = favorite }, func(g *game.Game) { g.Favorite = favorite })
}

func (a *app) getDisplay() config.DisplaySettings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.Display
}

// saveDisplay enregistre la présentation de la bibliothèque (vue, taille, tri).
func (a *app) saveDisplay(d config.DisplaySettings) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.settings
	s.Display = d.Normalized()
	if err := config.Save(a.settingsPath, s); err != nil {
		return a.logged(fmt.Errorf("impossible d'enregistrer l'affichage : %v", err))
	}
	a.settings = s
	return nil
}

// updateOverride modifie les corrections d'un jeu, les enregistre et relance le scan.
func (a *app) updateOverride(id string, change func(*config.Override)) error {
	if err := a.saveOverride(id, change, nil); err != nil {
		return err
	}
	a.startScan()
	return nil
}

// saveOverride modifie les corrections d'un jeu et les enregistre. apply, s'il
// est donné, met à jour le jeu en mémoire (changement qui ne demande pas de scan).
func (a *app) saveOverride(id string, change func(*config.Override), apply func(*game.Game)) error {
	a.mu.Lock()
	s := a.settings
	overrides := make(map[string]config.Override, len(s.Overrides)+1)
	for k, v := range s.Overrides {
		overrides[k] = v
	}
	o := overrides[id]
	change(&o)
	if o.Empty() {
		delete(overrides, id)
	} else {
		overrides[id] = o
	}
	s.Overrides = overrides
	if err := config.Save(a.settingsPath, s); err != nil {
		a.mu.Unlock()
		return a.logged(fmt.Errorf("impossible d'enregistrer : %v", err))
	}
	a.settings = s
	if g, ok := a.games[id]; ok && apply != nil {
		apply(&g)
		a.games[id] = g
	}
	a.mu.Unlock()
	return nil
}
