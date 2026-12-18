package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

// Les fonctions liées à la WebView tournent sur le thread de la fenêtre :
// tout ce qui peut prendre du temps (scan, jaquettes) part dans une goroutine
// et renvoie son résultat à l'interface par w.Dispatch.

type app struct {
	w            webview2.WebView
	settingsPath string
	exeDir       string
	covers       *coverCache // jeu Steam trouvé pour chaque nom
	images       *coverStore // images en cache dans covers\
	http         *http.Client
	coverMu      sync.Mutex      // une seule passe de jaquettes à la fois
	full         fullscreenState // utilisé seulement sur le thread de la fenêtre
	details      *detailsCache   // textes des fiches (details.json)
	hotkeys      *hotkeys        // raccourci global « afficher la fenêtre »
	tray         trayIcon        // icône de la zone de notification
	awake        *keepAwake      // pas de mise en veille en mode console
	quitting     bool            // « Quitter » demandé : le bouton × ne cache plus la fenêtre

	mu       sync.Mutex
	settings Settings
	games    map[string]Game
	scanning bool
	rescan   bool // paramètres changés pendant un scan : on recommence à la fin

	detailsBusy map[string]bool  // fiches en cours de préparation
	sizes       map[string]int64 // taille du dossier de chaque jeu, calculée à l'ouverture de sa fiche
}

type settingsView struct {
	Settings
	SteamDetected   string `json:"steamDetected"`   // chemin de Steam trouvé dans le registre
	EpicDataDefault string `json:"epicDataDefault"` // dossier de données Epic par défaut
	LogDirDefault   string `json:"logDirDefault"`   // dossier de l'exe
	LogFile         string `json:"logFile"`         // fichier du journal de l'heure en cours
	SettingsFile    string `json:"settingsFile"`    // settings.json (rubrique « À propos »)
	// Defaults : valeurs par défaut, pour les boutons « Par défaut » de la page.
	Defaults Settings `json:"defaults"`
}

// eval exécute du JavaScript dans la page, depuis n'importe quelle goroutine.
func (a *app) eval(fn string, arg any) {
	data, err := json.Marshal(arg)
	if err != nil {
		logError("app", "", "%s : %v", fn, err)
		return
	}
	a.w.Dispatch(func() { a.w.Eval("window." + fn + "(" + string(data) + ")") })
}

// startScan lance une recherche des jeux en arrière-plan. Le résultat arrive
// dans window.onScanDone côté interface, avec les jaquettes déjà en cache ;
// les autres arrivent ensuite une à une dans window.onCover.
func (a *app) startScan() {
	a.mu.Lock()
	if a.scanning {
		a.rescan = true
		a.mu.Unlock()
		return
	}
	a.scanning = true
	s := a.settings
	a.mu.Unlock()

	go func() {
		start := time.Now()
		env := detectEnv()
		if s.Windows.Enabled {
			env.PackageDirs = packageDirs(s.Windows.Apps)
		}
		env.Store = a.details.storeSnapshot()
		list := scanAll(s, env)
		var todo []Game
		if s.Covers.SteamSearch {
			todo = applyCachedCovers(list, a.covers, time.Now())
		}
		cached := 0
		for i := range list {
			if key := coverKey(list[i]); key != "" && a.images.has(key) {
				list[i].Cover = a.images.url(key)
				cached++
			}
		}
		if list == nil {
			list = []Game{}
		}
		logInfo("scan", "", "scan terminé en %s, %d jaquettes déjà en cache", time.Since(start).Round(time.Millisecond), cached)

		byID := make(map[string]Game, len(list))
		for _, g := range list {
			byID[g.ID] = g
		}
		a.mu.Lock()
		a.games, a.scanning = byID, false
		again := a.rescan
		a.rescan = false
		a.mu.Unlock()

		a.eval("onScanDone", list)
		a.updateTrayTip()
		if again {
			a.startScan()
			return
		}
		steamRoot := s.Steam.Path
		if steamRoot == "" {
			steamRoot = env.SteamAutoPath
		}
		a.coverPass(list, todo, steamRoot)
	}()
}

// gameDetails prépare la fiche d'un jeu en arrière-plan. Elle arrive dans
// window.onDetails({id, details}) ; une seconde fois avec la taille du dossier
// si elle n'était pas encore connue (sizeBytes vaut -1 en attendant).
func (a *app) gameDetails(id string) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.detailsBusy[id] {
		a.mu.Unlock()
		return nil
	}
	a.detailsBusy[id] = true
	s := a.settings
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			delete(a.detailsBusy, id)
			a.mu.Unlock()
		}()
		steamRoot := s.Steam.Path
		if steamRoot == "" {
			steamRoot = steamAutoPath()
		}
		src := detailsSource{
			client: a.http, images: a.images, cache: a.details, steamRoot: steamRoot,
			findSteam: func(g Game) int {
				if e, ok := a.covers.get(g.Name); ok && (e.AppID != 0 || time.Since(e.Checked) < coverRetryAfter) {
					return e.AppID
				}
				if !s.Covers.SteamSearch {
					return 0
				}
				appID, err := lookupCover(a.http, a.covers, g)
				if err != nil {
					logWarn("details", "", "%q : recherche sur le Steam Store impossible : %v", g.Name, err)
				}
				return appID
			},
			coverFound: func(g Game) { a.images.fetchCovers([]Game{g}, steamRoot, a.coverReady) },
			store: func(g Game) storeProduct {
				p, fetched := a.details.storeProduct(a.http, packageFamily(g.AppID))
				if fetched {
					a.startScan() // nom et jaquette du Store dans la bibliothèque
				}
				return p
			},
		}
		d := src.loadDetails(g)
		if d.Hero != "" {
			d.Hero = a.images.url(d.Hero)
		}
		if d.Logo != "" {
			d.Logo = a.images.url(d.Logo)
		}
		if d.Icon != "" {
			d.Icon = a.images.url(d.Icon)
		}
		a.mu.Lock()
		size, known := a.sizes[id]
		a.mu.Unlock()
		d.SizeBytes = -1
		if known {
			d.SizeBytes = size
		}
		a.eval("onDetails", map[string]any{"id": id, "details": d})
		if known || !isDir(g.InstallDir) {
			return
		}
		size = dirSize(g.InstallDir)
		a.mu.Lock()
		a.sizes[id] = size
		a.mu.Unlock()
		d.SizeBytes = size
		a.eval("onDetails", map[string]any{"id": id, "details": d})
	}()
	return nil
}

// coverReady enregistre une jaquette mise en cache et l'envoie à l'interface.
func (a *app) coverReady(g Game, key string) {
	u := a.images.url(key)
	a.mu.Lock()
	if cur, ok := a.games[g.ID]; ok {
		cur.Cover, cur.SteamAppID = u, g.SteamAppID
		a.games[g.ID] = cur
	}
	a.mu.Unlock()
	a.eval("onCover", map[string]string{"id": g.ID, "cover": u})
}

// coverPass télécharge les jaquettes manquantes, puis cherche sur le Steam
// Store celles des jeux inconnus. Une seule passe à la fois.
func (a *app) coverPass(list, todo []Game, steamRoot string) {
	a.coverMu.Lock()
	defer a.coverMu.Unlock()

	// Jeux dont la jaquette est en cours : l'interface les distingue des jeux
	// sans jaquette. Chaque envoi remplace la liste précédente ; wait : secondes
	// de pause imposées par le Steam Store (trop de requêtes), 0 sinon.
	pending := coverPending(list, todo, a.images.hasFailed)
	sendPending := func(wait int) {
		ids := make([]string, 0, len(pending))
		for id := range pending {
			ids = append(ids, id)
		}
		a.eval("onCoverPending", map[string]any{"ids": ids, "wait": wait})
	}
	sendPending(0)

	// Jeux Windows : fiche du Microsoft Store (nom, jaquette) à demander ou à
	// rafraîchir. S'il y en a une nouvelle, on refait un scan (sans réseau) pour
	// afficher le vrai nom ; sa passe de jaquettes téléchargera l'image.
	newStore := false
	storeWait := map[string]bool{} // jeux Windows dont la jaquette arrivera avec ce nouveau scan
	for _, g := range list {
		if g.Source == "windows" {
			if _, fetched := a.details.storeProduct(a.http, packageFamily(g.AppID)); fetched {
				newStore = true
				if g.Cover == "" {
					storeWait[g.ID] = true
				}
			}
		}
	}
	if newStore {
		defer a.startScan()
	}

	a.images.fetchCovers(list, steamRoot, a.coverReady)

	// Téléchargements finis : il ne reste que les recherches sur le Steam Store.
	wanted := map[string]bool{}
	for _, g := range todo {
		wanted[g.ID] = true
	}
	for id := range pending {
		if !wanted[id] && !storeWait[id] {
			delete(pending, id)
		}
	}
	sendPending(0)
	defer func() {
		// Fin de la passe (ou recherche interrompue) : plus rien en cours, sauf
		// les jeux Windows dont le nouveau scan va chercher la jaquette.
		pending = storeWait
		sendPending(0)
	}()

	if len(todo) > 0 {
		logInfo("covers", "", "recherche de %d jeux sur le Steam Store", len(todo))
		found, waits := 0, 0
		for i := 0; i < len(todo); i++ {
			g := todo[i]
			if i > 0 {
				time.Sleep(time.Second) // rester poli avec le Steam Store
			}
			appID, err := lookupCover(a.http, a.covers, g)
			if errors.Is(err, errRateLimited) && waits < 3 {
				waits++
				logWarn("covers", "", "%v : pause d'une minute avant de reprendre (%q)", err, g.Name)
				sendPending(int(time.Minute / time.Second))
				time.Sleep(time.Minute)
				sendPending(0)
				i-- // même jeu
				continue
			}
			if err != nil {
				logWarn("covers", "", "recherche de jaquettes interrompue : %v (elle reprendra au prochain scan)", err)
				break
			}
			if appID != 0 {
				found++
				g.SteamAppID = appID
				a.images.fetchCovers([]Game{g}, steamRoot, a.coverReady)
			}
			delete(pending, g.ID)
			sendPending(0)
		}
		logInfo("covers", "", "recherche terminée : %d jeux trouvés sur %d", found, len(todo))
	}

	// Les images des jeux qui ne sont plus là sont supprimées du cache.
	keep := map[string]bool{}
	a.mu.Lock()
	for _, g := range a.games {
		if k := coverKey(g); k != "" {
			keep[k] = true
		}
	}
	a.mu.Unlock()
	a.images.prune(keep)
}

func (a *app) game(id string) (Game, error) {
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
	allowForeground()
	switch {
	case g.Source == "windows":
		// Comme depuis le menu Démarrer. L'AppId a été vérifié (validAppID) : pas d'espace ni de guillemet.
		if !validAppID(g.AppID) {
			return a.logged(fmt.Errorf("AppId invalide : %s", g.AppID))
		}
		logInfo("launch", "", "%q par explorer.exe %s", g.Name, g.LaunchURL)
		err = shellRun(explorerPath(), g.LaunchURL, "")
	case !g.Direct():
		logInfo("launch", "", "%q par %s", g.Name, g.LaunchURL)
		err = shellOpen(g.LaunchURL, "")
	case !isFile(g.Exe):
		err = fmt.Errorf("exécutable introuvable : %s", g.Exe)
	default:
		logInfo("launch", g.Exe, "%q", g.Name)
		// Beaucoup de jeux cherchent leurs fichiers à partir du dossier courant.
		err = shellOpen(g.Exe, filepath.Dir(g.Exe))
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
	if err := saveSettings(a.settingsPath, s); err != nil {
		logWarn("launch", a.settingsPath, "date du lancement non enregistrée : %v", err)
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
	Effects   EffectsSettings  `json:"effects"`
	Launch    LaunchSettings   `json:"launch"`
	Shortcuts ShortcutSettings `json:"shortcuts"`
}

func (a *app) getPrefs() prefsView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return prefsView{Effects: a.settings.Effects, Launch: a.settings.Launch, Shortcuts: a.settings.Shortcuts}
}

// explorerPath : C:\Windows\explorer.exe, plutôt qu'un explorer.exe cherché dans le PATH.
func explorerPath() string {
	if dir, err := windows.GetWindowsDirectory(); err == nil && dir != "" {
		return filepath.Join(dir, "explorer.exe")
	}
	return "explorer.exe"
}

func (a *app) logged(err error) error {
	if err != nil {
		logError("app", "", "%v", err)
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
	logWarn("covers", url, "%q : image impossible à charger, %s", name, next)
}

func (a *app) openFolder(id string) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	if !isDir(g.InstallDir) {
		return fmt.Errorf("dossier introuvable : %s", g.InstallDir)
	}
	return shellOpen(g.InstallDir, "")
}

// openLog ouvre le journal de l'heure en cours, ou son dossier s'il est vide.
func (a *app) openLog() error {
	p := logFile.currentPath()
	if isFile(p) {
		return shellOpen(p, "")
	}
	if dir := filepath.Dir(p); isDir(dir) {
		return shellOpen(dir, "")
	}
	return fmt.Errorf("aucun journal pour l'instant (%s)", p)
}

func (a *app) getSettings() settingsView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return settingsView{
		Settings:        a.settings,
		SteamDetected:   steamAutoPath(),
		EpicDataDefault: epicDataDir(),
		LogDirDefault:   a.exeDir,
		LogFile:         logFile.currentPath(),
		SettingsFile:    a.settingsPath,
		Defaults:        defaultSettings(),
	}
}

// saveSettings enregistre les réglages (les corrections de jeux sont gardées),
// relance le scan et renvoie la liste des dossiers introuvables.
func (a *app) saveSettings(in Settings) ([]string, error) {
	s := in.normalized()
	if bad := invalidAppIDs(s.Windows.Apps); len(bad) > 0 {
		return nil, fmt.Errorf("AppId invalide : %s. Forme attendue : Paquet_éditeur!App, "+
			"par exemple ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game (colonne AppID de Get-StartApps)",
			strings.Join(bad, ", "))
	}
	if err := s.Shortcuts.check(); err != nil {
		return nil, err
	}
	// Raccourci global d'abord : s'il est refusé (déjà pris), rien n'est enregistré.
	if err := a.hotkeys.set(s.Shortcuts.ShowWindow); err != nil {
		return nil, a.logged(err)
	}
	a.mu.Lock()
	s.Overrides = a.settings.Overrides
	s.Played = a.settings.Played
	s.Display = a.settings.Display // réglé depuis la bibliothèque, pas depuis cette page
	if err := saveSettings(a.settingsPath, s); err != nil {
		a.mu.Unlock()
		return nil, a.logged(fmt.Errorf("impossible d'enregistrer les paramètres : %v", err))
	}
	a.settings = s
	a.mu.Unlock()

	setupLogging(s.Log, a.exeDir)
	logInfo("app", a.settingsPath, "paramètres enregistrés")
	sysErr := a.applySystem()
	a.startScan()
	if sysErr != nil {
		return nil, a.logged(sysErr)
	}
	missing := s.missingFolders()
	for _, m := range missing {
		logWarn("app", m, "dossier configuré introuvable")
	}
	return missing, nil
}

func (a *app) pickFolder(start string) (string, error) {
	return pickFolder(uintptr(a.w.Window()), "Choisis un dossier", start)
}

type exeChoice struct {
	Candidates []exeCandidate `json:"candidates"`
	Current    string         `json:"current"` // exe lancé actuellement (chemin complet)
	Custom     string         `json:"custom"`  // exe choisi à la main, vide = automatique
}

// exeCandidates liste les .exe proposés pour un jeu lancé directement.
func (a *app) exeCandidates(id string) (exeChoice, error) {
	g, err := a.game(id)
	if err != nil {
		return exeChoice{}, err
	}
	ch := exeChoice{Candidates: []exeCandidate{}, Current: g.Exe}
	if !g.Direct() {
		return ch, nil
	}
	if c := findExeCandidates(g.InstallDir, g.DefaultName, g.Source == "battlenet"); len(c) > 0 {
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
			!isFile(filepath.Join(g.InstallDir, exe)) {
			return fmt.Errorf("exécutable invalide : %s", exe)
		}
	}
	logInfo("app", g.InstallDir, "jeu %q modifié : nom=%q exe=%q", g.DefaultName, name, exe)
	return a.updateOverride(id, func(o *Override) { o.Name, o.Exe = name, exe })
}

func (a *app) setHidden(id string, hidden bool) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	logInfo("app", "", "jeu %q masqué=%v", g.Name, hidden)
	return a.updateOverride(id, func(o *Override) { o.Hidden = hidden })
}

// setFavorite ajoute ou retire un jeu des favoris, sans relancer le scan.
func (a *app) setFavorite(id string, favorite bool) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	logInfo("app", "", "jeu %q favori=%v", g.Name, favorite)
	return a.saveOverride(id, func(o *Override) { o.Favorite = favorite }, func(g *Game) { g.Favorite = favorite })
}

func (a *app) getDisplay() DisplaySettings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.Display
}

// saveDisplay enregistre la présentation de la bibliothèque (vue, taille, tri).
func (a *app) saveDisplay(d DisplaySettings) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.settings
	s.Display = d.normalized()
	if err := saveSettings(a.settingsPath, s); err != nil {
		return a.logged(fmt.Errorf("impossible d'enregistrer l'affichage : %v", err))
	}
	a.settings = s
	return nil
}

// updateOverride modifie les corrections d'un jeu, les enregistre et relance le scan.
func (a *app) updateOverride(id string, change func(*Override)) error {
	if err := a.saveOverride(id, change, nil); err != nil {
		return err
	}
	a.startScan()
	return nil
}

// saveOverride modifie les corrections d'un jeu et les enregistre. apply, s'il
// est donné, met à jour le jeu en mémoire (changement qui ne demande pas de scan).
func (a *app) saveOverride(id string, change func(*Override), apply func(*Game)) error {
	a.mu.Lock()
	s := a.settings
	overrides := make(map[string]Override, len(s.Overrides)+1)
	for k, v := range s.Overrides {
		overrides[k] = v
	}
	o := overrides[id]
	change(&o)
	if o.empty() {
		delete(overrides, id)
	} else {
		overrides[id] = o
	}
	s.Overrides = overrides
	if err := saveSettings(a.settingsPath, s); err != nil {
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

func shellOpen(target, dir string) error { return shellRun(target, "", dir) }

// shellRun ouvre un fichier, une adresse ou un programme (avec ses arguments).
func shellRun(target, args, dir string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var params *uint16
	if args != "" {
		if params, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	var cwd *uint16
	if dir != "" {
		if cwd, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, verb, file, params, cwd, windows.SW_SHOWNORMAL)
}

func fatal(msg string) {
	logError("app", "", "%s", msg)
	text, _ := windows.UTF16PtrFromString(msg)
	title, _ := windows.UTF16PtrFromString("Game Launcher")
	windows.MessageBox(0, text, title, windows.MB_OK|windows.MB_ICONERROR)
	os.Exit(1)
}

// Tout ce que l'appli écrit est dans son propre dossier, à côté de GameLauncher.exe :
//
//	settings.json   réglages
//	covers.json     jeu Steam trouvé pour chaque nom de jeu
//	details.json    textes des fiches de jeux (Steam Store)
//	covers\         images des jaquettes
//	webview\        données de la fenêtre (WebView2)
//	game-launcher-AAAA-MM-JJThh.log   journal (dossier modifiable dans les paramètres)
//
// Supprimer ce dossier supprime l'appli entièrement.

// migrateOldFiles reprend les fichiers des premières versions, rangés dans
// %APPDATA% et %LOCALAPPDATA%, et signale ces anciens dossiers dans le journal.
func migrateOldFiles(exeDir string) {
	var oldDirs []string
	if d, err := os.UserConfigDir(); err == nil {
		oldDirs = append(oldDirs, filepath.Join(d, "GameLauncher"))
	}
	if d, err := os.UserCacheDir(); err == nil {
		oldDirs = append(oldDirs, filepath.Join(d, "GameLauncher"))
	}
	for _, old := range oldDirs {
		if !isDir(old) {
			continue
		}
		for _, name := range []string{"settings.json", "covers.json"} {
			src, dst := filepath.Join(old, name), filepath.Join(exeDir, name)
			if !isFile(src) || isFile(dst) {
				continue
			}
			if data, err := os.ReadFile(src); err == nil && os.WriteFile(dst, data, 0o644) == nil {
				logInfo("app", src, "repris depuis l'ancien emplacement")
			}
		}
		logWarn("app", old, "ancien dossier de Game Launcher, plus utilisé : tu peux le supprimer")
	}
}

// checkWritable vérifie que l'appli peut écrire dans son dossier.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

func main() {
	exePath, err := os.Executable()
	if err != nil {
		fatal("Emplacement de GameLauncher.exe introuvable.")
	}
	exeDir := filepath.Dir(exePath)
	autostart := startedWithWindows()
	if otherInstance(exeDir, autostart) {
		return // déjà ouverte : sa fenêtre réapparaît
	}
	if err := checkWritable(exeDir); err != nil {
		fatal(fmt.Sprintf("Game Launcher range ses réglages dans son propre dossier, mais ne peut pas y écrire :\n%s\n\n%v\n\n"+
			"Place GameLauncher.exe dans un dossier où tu as les droits d'écriture (pas dans Program Files).", exeDir, err))
	}

	a := &app{
		settingsPath: filepath.Join(exeDir, "settings.json"),
		exeDir:       exeDir,
		http:         &http.Client{Timeout: 15 * time.Second},
	}
	// Journal provisoire, le temps de lire les réglages qui disent où il va.
	setupLogging(LogSettings{Level: "info"}, exeDir)
	migrateOldFiles(exeDir)
	settings, loadErr := loadSettings(a.settingsPath)
	a.settings = settings.normalized()
	setupLogging(a.settings.Log, exeDir)
	logInfo("app", exePath, "démarrage, paramètres : %s", a.settingsPath)
	if loadErr != nil {
		fatal(fmt.Sprintf("Le fichier de paramètres est illisible :\n%s\n\n%v\n\n"+
			"Corrige-le ou supprime-le pour repartir des réglages par défaut.", a.settingsPath, loadErr))
	}
	a.covers = loadCoverCache(filepath.Join(exeDir, "covers.json"))
	a.details = loadDetailsCache(filepath.Join(exeDir, "details.json"))
	a.detailsBusy, a.sizes = map[string]bool{}, map[string]int64{}
	a.images = newCoverStore(filepath.Join(exeDir, "covers"), a.http)

	// Serveur local des images en cache, accessible seulement depuis ce PC.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(fmt.Sprintf("Impossible de démarrer le serveur local des jaquettes : %v", err))
	}
	a.images.baseURL = "http://" + ln.Addr().String() + "/covers/"
	go func() {
		srv := &http.Server{Handler: a.images, ReadHeaderTimeout: 5 * time.Second}
		if err := srv.Serve(ln); err != nil {
			logError("covers", "", "serveur local des jaquettes arrêté : %v", err)
		}
	}()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(exeDir, "webview"),
		WindowOptions: webview2.WindowOptions{
			Title:  "Game Launcher",
			Width:  1280,
			Height: 800,
			Center: true,
			IconId: 1, // icône de GameLauncher.exe (winres/winres.json), aussi dans la barre des tâches
		},
	})
	if w == nil {
		fatal("Impossible d'ouvrir la fenêtre.\n\nLe composant Microsoft Edge WebView2 Runtime est peut-être absent " +
			"(il est inclus dans Windows 11 et dans les Windows 10 à jour).")
	}
	defer w.Destroy()
	a.w = w
	w.SetSize(1000, 600, webview2.HintMin)
	a.setupFrame() // pas de barre de titre Windows : l'en-tête de l'appli la remplace
	a.tray.hwnd = uintptr(w.Window())
	a.awake = startKeepAwake()
	if err := a.applySystem(); err != nil {
		logWarn("app", "", "%v", err)
	}
	defer a.tray.show(false, false)
	// Lancée avec Windows : directement dans la zone de notification (ou réduite, sans icône).
	if sys := a.settings.System; autostart && sys.Autostart && sys.StartHidden {
		if sys.Tray {
			a.hideWindow()
		} else {
			procShowWindow.Call(uintptr(w.Window()), swShowMinNoActive)
		}
	}
	a.hotkeys = startHotkeys(a.showWindow)
	if key := a.settings.Shortcuts.ShowWindow; key != "" {
		if err := a.hotkeys.set(key); err != nil {
			logWarn("app", "", "raccourci global « afficher la fenêtre » : %v", err)
		} else {
			logInfo("app", "", "raccourci global « afficher la fenêtre » : %s", key)
		}
	}

	for name, fn := range map[string]any{
		"goScan":          a.startScan,
		"goLaunch":        a.launch,
		"goOpenFolder":    a.openFolder,
		"goOpenLog":       a.openLog,
		"goCoverFailed":   a.coverFailed,
		"goGetSettings":   a.getSettings,
		"goSaveSettings":  a.saveSettings,
		"goPickFolder":    a.pickFolder,
		"goExeCandidates": a.exeCandidates,
		"goEditGame":      a.editGame,
		"goSetHidden":     a.setHidden,
		"goSetFavorite":   a.setFavorite,
		"goGetDisplay":    a.getDisplay,
		"goGetPrefs":      a.getPrefs,
		"goSaveDisplay":   a.saveDisplay,
		"goSetFullscreen": a.setFullscreen,
		"goGameDetails":   a.gameDetails,
		"goWindow":        a.windowAction,
		"goWindowMaxed":   a.windowMaximized,
	} {
		if err := w.Bind(name, fn); err != nil {
			fatal(fmt.Sprintf("Erreur interne (%s) : %v", name, err))
		}
	}
	w.SetHtml(pageHTML())
	w.Run()
	logInfo("app", "", "fermeture")
}
