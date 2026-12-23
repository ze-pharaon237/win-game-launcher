// Package app est l'appli elle-même : la fenêtre (WebView2), les fonctions
// appelées par la page, le scan et les jaquettes en arrière-plan. Il assemble les
// autres packages ; tout ce qui appelle Windows passe par internal/win.
package app

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"

	"gamelauncher/internal/config"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/media"
	"gamelauncher/internal/ui"
	"gamelauncher/internal/win"
)

// Les fonctions liées à la WebView tournent sur le thread de la fenêtre :
// tout ce qui peut prendre du temps (scan, jaquettes) part dans une goroutine
// et renvoie son résultat à l'interface par w.Dispatch.

type app struct {
	w            webview2.WebView
	settingsPath string
	exeDir       string
	covers       *media.CoverCache // jeu Steam trouvé pour chaque nom
	images       *media.CoverStore // images en cache dans covers\
	http         *http.Client
	coverMu      sync.Mutex          // une seule passe de jaquettes à la fois
	full         win.Fullscreen      // utilisé seulement sur le thread de la fenêtre
	details      *media.DetailsCache // textes des fiches (details.json)
	hotkeys      *win.Hotkeys        // raccourcis globaux « afficher » et « réduire la fenêtre »
	tray         *win.Tray           // icône de la zone de notification
	awake        *win.KeepAwake      // pas de mise en veille en mode console
	quitting     bool                // « Quitter » demandé : le bouton × ne cache plus la fenêtre

	stateMu       sync.Mutex
	winState      int  // dernier état de la fenêtre envoyé à l'interface (win.StateMinimized…), -1 : jamais
	hotkeysPaused bool // saisie d'un raccourci en cours dans les paramètres

	chrome *edge.Chromium // WebView2 sous go-webview2 (webview_windows.go) ; nil : introuvable
	sleep  *pageSleep     // page en pause fenêtre réduite ou cachée ; nil : impossible
	queue  pageQueue      // messages pour la page gardés pendant ce temps

	mu           sync.Mutex
	settings     config.Settings
	games        map[string]game.Game
	scanning     bool
	rescan       bool        // scan demandé pendant un scan : on recommence à la fin
	rescanManual bool        // … demandé par la page ou les réglages (pas seulement la surveillance)
	gamesPath    string      // games.json : liste du dernier scan
	cachedList   []game.Game // liste de games.json, pour la page, jusqu'à la fin du premier scan
	lastCache    []byte      // contenu de games.json écrit au dernier scan

	watcher watcher  // nouveaux jeux détectés tout seuls (watch_windows.go)
	upd     updater  // nouvelle version (update_windows.go)
	pad     padWatch // bouton Xbox de la manette (gamepad_windows.go)

	detailsBusy map[string]bool  // fiches en cours de préparation
	sizes       map[string]int64 // taille du dossier de chaque jeu, calculée à l'ouverture de sa fiche
}

// bind rend fn appelable par la page sous le nom name, enveloppée pour le journal (logBinding).
func (a *app) bind(name string, fn any) error {
	wrapped, err := logBinding(name, fn)
	if err != nil {
		return err
	}
	return a.w.Bind(name, wrapped)
}

// eval exécute du JavaScript dans la page, depuis n'importe quelle goroutine. Fenêtre réduite
// ou cachée, il attend son retour (pageQueue).
func (a *app) eval(fn string, arg any) {
	data, err := json.Marshal(arg)
	if err != nil {
		logging.Error("app", "", "%s : %v", fn, err)
		return
	}
	js := "window." + fn + "(" + string(data) + ")"
	if a.queue.hold(msgKey(fn, arg), js) {
		return
	}
	a.w.Dispatch(func() { a.w.Eval(js) })
}

// hwnd : la fenêtre de l'appli, pour internal/win.
func (a *app) hwnd() uintptr { return uintptr(a.w.Window()) }

func fatal(msg string) {
	logging.Error("app", "", "%s", msg)
	win.ErrorBox(appName, msg)
	os.Exit(1)
}

// Tout ce que l'appli écrit est dans son propre dossier, à côté de ngblays-game-launcher.exe :
//
//	settings.json   réglages
//	games.json      liste du dernier scan, affichée dès le démarrage
//	covers.json     jeu Steam trouvé pour chaque nom de jeu
//	details.json    textes des fiches de jeux (Steam Store)
//	covers\         images des jaquettes
//	webview\        données de la fenêtre (WebView2)
//	updates\        nouvelle version téléchargée, vidé au démarrage
//	logs\           journal, ngblays-game-launcher-AAAA-MM-JJThh.log (dossier modifiable
//	                dans les paramètres)
//
// Supprimer ce dossier supprime l'appli entièrement.

// logDirDefault : dossier du journal quand les paramètres n'en donnent pas.
func (a *app) logDirDefault() string { return filepath.Join(a.exeDir, "logs") }

// checkWritable vérifie que l'appli peut écrire dans son dossier.
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".write-test-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

// Run démarre l'appli et attend la fermeture de sa fenêtre. version : celle du fichier VERSION.
func Run(version string) {
	appVersion = version
	exePath, err := os.Executable()
	if err != nil {
		fatal("Emplacement de ngblays-game-launcher.exe introuvable.")
	}
	exeDir := filepath.Dir(exePath)
	autostart := win.StartedWithWindows()
	// Relancée par une mise à jour : l'instance précédente est peut-être encore en train de se fermer.
	wait := time.Duration(0)
	if hasArg(argUpdated) {
		wait = 20 * time.Second
	}
	if win.OtherInstance(exeDir, autostart || hasArg(argHidden), wait) {
		return // déjà ouverte : sa fenêtre réapparaît
	}
	if err := checkWritable(exeDir); err != nil {
		fatal(fmt.Sprintf(appName+" range ses réglages dans son propre dossier, mais ne peut pas y écrire :\n%s\n\n%v\n\n"+
			"Place ngblays-game-launcher.exe dans un dossier où tu as les droits d'écriture (pas dans Program Files).", exeDir, err))
	}

	a := &app{
		settingsPath: filepath.Join(exeDir, "settings.json"),
		gamesPath:    filepath.Join(exeDir, "games.json"),
		exeDir:       exeDir,
		http:         &http.Client{Timeout: 15 * time.Second},
		winState:     -1,
	}
	// Journal provisoire, le temps de lire les réglages qui disent où il va.
	logging.Setup("", a.logDirDefault(), "info")
	settings, loadErr := config.Load(a.settingsPath)
	a.settings = settings.Normalized()
	logging.Setup(a.settings.Log.Dir, a.logDirDefault(), a.settings.Log.Level)
	logging.Info("app", exePath, "démarrage de la version %s, paramètres : %s", appVersion, a.settingsPath)
	if loadErr != nil {
		fatal(fmt.Sprintf("Le fichier de paramètres est illisible :\n%s\n\n%v\n\n"+
			"Corrige-le ou supprime-le pour repartir des réglages par défaut.", a.settingsPath, loadErr))
	}
	a.covers = media.LoadCoverCache(filepath.Join(exeDir, "covers.json"))
	a.details = media.LoadDetailsCache(filepath.Join(exeDir, "details.json"))
	a.detailsBusy, a.sizes = map[string]bool{}, map[string]int64{}
	a.images = media.NewCoverStore(filepath.Join(exeDir, "covers"), a.http)

	// Serveur local des images en cache, accessible seulement depuis ce PC.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fatal(fmt.Sprintf("Impossible de démarrer le serveur local des jaquettes : %v", err))
	}
	a.images.BaseURL = "http://" + ln.Addr().String() + "/covers/"
	a.loadGamesCache() // après BaseURL : adresses des jaquettes en cache
	go func() {
		srv := &http.Server{Handler: a.images, ReadHeaderTimeout: 5 * time.Second}
		if err := srv.Serve(ln); err != nil {
			logging.Error("covers", "", "serveur local des jaquettes arrêté : %v", err)
		}
	}()

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  filepath.Join(exeDir, "webview"),
		WindowOptions: webview2.WindowOptions{
			Title:  appName,
			Width:  1280,
			Height: 800,
			Center: true,
			IconId: 1, // icône de ngblays-game-launcher.exe (assets/winres/winres.json), aussi dans la barre des tâches
		},
	})
	if w == nil {
		fatal("Impossible d'ouvrir la fenêtre.\n\nLe composant Microsoft Edge WebView2 Runtime est peut-être absent " +
			"(il est inclus dans Windows 11 et dans les Windows 10 à jour).")
	}
	defer w.Destroy()
	a.w = w
	a.chrome = chromiumOf(w)
	a.sleep = newPageSleep(w, a.chrome)
	w.SetSize(1000, 600, webview2.HintMin)
	hwnd := a.hwnd()
	a.tray = win.NewTray(hwnd)
	win.SetupFrame(hwnd, a.frameEvents()) // pas de barre de titre Windows : l'en-tête de l'appli la remplace
	a.awake = win.StartKeepAwake()
	if err := a.applySystem(); err != nil {
		logging.Warn("app", "", "%v", err)
	}
	defer a.tray.Show(false, false)
	// Lancée avec Windows : directement dans la zone de notification (ou réduite, sans icône).
	// De même après une mise à jour installée fenêtre cachée.
	if sys := a.settings.System; autostart && sys.Autostart && sys.StartHidden || hasArg(argHidden) {
		if sys.Tray {
			a.hideWindow()
		} else {
			win.MinimizeNoActivate(hwnd)
		}
	}
	a.hotkeys = win.StartHotkeys(a.hotkeyPressed)
	if sc, pad := a.settings.Shortcuts, a.settings.Gamepad.Toggle; sc.ShowWindow != "" || sc.MinimizeWindow != "" || pad {
		if err := a.setHotkeys(sc, pad); err != nil {
			logging.Warn("app", "", "raccourcis globaux : %v", err)
		} else {
			logging.Info("app", "", "raccourcis globaux : afficher la fenêtre %q, réduire la fenêtre %q", sc.ShowWindow, sc.MinimizeWindow)
		}
	}
	a.applyGamepad()

	for name, fn := range map[string]any{
		"goScan":          a.startScan,
		"goCachedGames":   a.cachedGames,
		"goLaunch":        a.launch,
		"goOpenFolder":    a.openFolder,
		"goOpenLog":       a.openLog,
		"goOpenAppDir":    a.openAppDir,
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
		"goPauseHotkeys":  a.pauseHotkeys,
		"goGetUpdate":     a.updateView,
		"goCheckUpdate":   a.checkUpdate,
		"goInstallUpdate": a.installUpdate,
		"goOpenRelease":   a.openRelease,
	} {
		if err := a.bind(name, fn); err != nil {
			fatal(fmt.Sprintf("Erreur interne (%s) : %v", name, err))
		}
	}
	// Messages de la page pour le journal : sans l'enveloppe de bind (ni appel noté, ni boucle).
	if err := w.Bind("goLog", pageLog); err != nil {
		fatal(fmt.Sprintf("Erreur interne (goLog) : %v", err))
	}
	w.SetHtml(ui.Page(appVersion))
	a.startUpdates()
	w.Run()
	logging.Info("app", "", "fermeture")
}
