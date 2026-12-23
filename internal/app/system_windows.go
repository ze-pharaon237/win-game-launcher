package app

import (
	"fmt"

	"gamelauncher/internal/config"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/win"
)

// Ce que fait l'appli de sa fenêtre : boutons de l'en-tête, plein écran,
// raccourci global, icône de la zone de notification (fenêtre cachée plutôt que
// fermée ou réduite), démarrage avec Windows, pas de mise en veille en mode console.
// Les appels à Windows eux-mêmes sont dans internal/win.

// frameEvents : réponses aux événements de la fenêtre (sur son thread).
func (a *app) frameEvents() win.FrameEvents {
	return win.FrameEvents{
		TaskbarCreated: func() { a.tray.Show(a.system().Tray, true) }, // l'Explorateur a redémarré : l'icône est à remettre
		ShowRequested:  a.showWindow,                                  // ngblays-game-launcher.exe relancé alors qu'il tournait déjà
		TrayClick:      a.showWindow,
		TrayMenu:       a.trayMenu,
		CloseRequested: func() bool {
			if a.hideOnClose() {
				a.hideWindow()
				return true
			}
			return false
		},
		StateChanged:      a.sendWindowState,
		VisibilityChanged: a.visibilityChanged,
		FrameActionDone:   a.focusPage,
	}
}

// focusPage rend le focus à la page (clavier et manette) si la fenêtre est au premier plan :
// après un déplacement de la fenêtre par son en-tête, ou à son retour (le focus donné par
// Windows à l'activation est perdu tant que la page est en pause). Sur le thread de la fenêtre.
func (a *app) focusPage() {
	hwnd := a.hwnd()
	if a.chrome != nil && win.State(hwnd) != win.StateMinimized && win.IsForeground(hwnd) {
		a.chrome.Focus()
	}
}

// visibilityChanged : fenêtre montrée, cachée, réduite ou restaurée (sur son thread).
func (a *app) visibilityChanged() {
	a.updateAwake()
	a.updatePage()
}

// updatePage met la page en pause quand la fenêtre est réduite ou cachée (webview_windows.go) ;
// à son retour, la page reprend et reçoit les messages gardés entre-temps.
func (a *app) updatePage() {
	hidden := win.State(a.hwnd()) == win.StateMinimized
	if hidden {
		a.queue.setHidden(true)
		a.sleep.setHidden(true)
		return
	}
	a.sleep.setHidden(false)
	held := a.queue.setHidden(false)
	for _, js := range held {
		a.w.Eval(js)
	}
	if len(held) > 0 {
		logging.Debug("app", "", "fenêtre visible : %d messages gardés envoyés à la page", len(held))
	}
	a.focusPage()
}

// sendWindowState prévient l'interface quand la fenêtre est réduite ou cachée (clavier
// et manette ignorés), ou de nouveau visible.
func (a *app) sendWindowState(st int) {
	a.stateMu.Lock()
	changed := st != a.winState
	a.winState = st
	a.stateMu.Unlock()
	if changed {
		a.eval("onWindowState", map[string]bool{"maximized": st == win.StateMaximized, "minimized": st == win.StateMinimized})
	}
}

// showWindow fait réapparaître la fenêtre (même réduite) et la met au premier
// plan. Appelé aussi sur le thread du raccourci global : Windows autorise le
// programme qui reçoit un raccourci global à passer au premier plan (le bouton Xbox
// passe par là, voir padHotkey).
func (a *app) showWindow() {
	hwnd := a.hwnd()
	if hwnd == 0 {
		return
	}
	if !win.Show(hwnd) {
		logging.Warn("app", "", "raccourci global : Windows n'a pas laissé la fenêtre passer au premier plan")
	}
	a.sendWindowState(win.State(hwnd))
	a.eval("onWindowShown", nil)
}

// hideWindow cache la fenêtre dans la zone de notification.
func (a *app) hideWindow() {
	win.Hide(a.hwnd())
	a.sendWindowState(win.StateMinimized)
	logging.Info("app", "", "fenêtre cachée dans la zone de notification")
}

func (a *app) system() config.SystemSettings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.System
}

// hideOnClose : le bouton × (ou Alt+F4) cache la fenêtre au lieu de quitter.
func (a *app) hideOnClose() bool {
	s := a.system()
	return s.Tray && s.CloseToTray && !a.quitting
}

// hideOnMinimize : le bouton — (et la réduction au lancement d'un jeu) cache la fenêtre.
func (a *app) hideOnMinimize() bool {
	s := a.system()
	return s.Tray && s.MinimizeToTray
}

// quit ferme vraiment l'appli (menu de l'icône de notification).
func (a *app) quit() {
	a.quitting = true
	win.Close(a.hwnd())
}

// windowAction : boutons et zones de l'en-tête (goWindow).
func (a *app) windowAction(action string) error {
	hwnd := a.hwnd()
	switch action {
	case "minimize":
		a.minimizeWindow()
	case "maximize":
		win.ToggleMaximize(hwnd)
	case "close":
		win.Close(hwnd)
	default:
		if !win.IsFrameAction(action) {
			return fmt.Errorf("action de fenêtre inconnue : %s", action)
		}
		if a.full.On() {
			return nil // plein écran : ni déplacement ni redimensionnement
		}
		return win.BeginFrameAction(hwnd, action)
	}
	return nil
}

// minimizeWindow : bouton — et raccourci global « réduire la fenêtre ». Sur le thread de la fenêtre.
func (a *app) minimizeWindow() {
	if a.hideOnMinimize() {
		a.hideWindow() // dans la zone de notification plutôt que la barre des tâches
		return
	}
	win.Minimize(a.hwnd())
}

// windowMaximized indique si la fenêtre est agrandie (pour l'icône du bouton).
func (a *app) windowMaximized() bool { return win.IsMaximized(a.hwnd()) }

// setFullscreen passe la fenêtre en plein écran ou la remet comme avant (goSetFullscreen).
// Renvoie l'état obtenu.
func (a *app) setFullscreen(on bool) bool {
	before := a.full.On()
	got := a.full.Set(a.hwnd(), on)
	if got != before {
		a.updateAwake()
	}
	return got
}

// Numéros des raccourcis globaux (win.Hotkeys).
const (
	hotkeyShow     = 1 // afficher la fenêtre ; même raccourci que « réduire » : alterne
	hotkeyMinimize = 2 // réduire la fenêtre
	hotkeyPad      = 3 // touche interne du bouton Xbox (win.PadKey, gamepad_windows.go)
)

// setHotkeys met en place les raccourcis globaux « afficher » et « réduire la fenêtre » (vide :
// aucun), et la touche interne du bouton Xbox si pad. Même raccourci pour « afficher » et
// « réduire » : un seul est enregistré, qui alterne (hotkeyPressed). Si l'un est refusé (déjà
// pris), les anciens restent.
func (a *app) setHotkeys(sc config.ShortcutSettings, pad bool) error {
	minimize := sc.MinimizeWindow
	if sc.ToggleWindow() {
		minimize = ""
	}
	keys := map[int]win.Hotkey{}
	for id, text := range map[int]string{hotkeyShow: sc.ShowWindow, hotkeyMinimize: minimize} {
		if text == "" {
			continue
		}
		s, err := config.ParseShortcut(text)
		if err != nil {
			return err
		}
		keys[id] = win.Hotkey{Mods: s.Mods, Key: s.VK, Name: s.String()}
	}
	if pad {
		keys[hotkeyPad] = win.Hotkey{Key: win.PadKey, Name: "la touche interne du bouton Xbox (0xE8)"}
	}
	return a.hotkeys.Set(keys)
}

// hotkeyPressed : appui sur un raccourci global, sur le thread des raccourcis (qui a le droit de
// mettre la fenêtre au premier plan, voir showWindow).
func (a *app) hotkeyPressed(id int) {
	if id == hotkeyPad {
		a.padHotkey()
		return
	}
	a.mu.Lock()
	toggle := a.settings.Shortcuts.ToggleWindow()
	a.mu.Unlock()
	hwnd := a.hwnd()
	shown := win.State(hwnd) != win.StateMinimized
	switch {
	case id == hotkeyMinimize && shown, id == hotkeyShow && toggle && shown && win.IsForeground(hwnd):
		a.w.Dispatch(a.minimizeWindow)
	case id == hotkeyShow:
		a.showWindow()
	}
}

// pauseHotkeys retire les raccourcis globaux pendant la saisie d'un raccourci dans les
// paramètres, puis les remet (goPauseHotkeys) : sinon Windows garderait pour lui l'appui sur un
// raccourci déjà pris, et la case ne le verrait pas.
func (a *app) pauseHotkeys(on bool) error {
	if err := a.hotkeys.Pause(on); err != nil {
		return err
	}
	a.stateMu.Lock()
	a.hotkeysPaused = on
	a.stateMu.Unlock()
	return nil
}

// trayTip : texte au survol de l'icône, avec le nombre de jeux, le dernier lancé et la
// nouvelle version s'il y en a une.
func (a *app) trayTip() string {
	newVersion, ready := a.latestUpdate()
	a.mu.Lock()
	defer a.mu.Unlock()
	n, last, lastAt := 0, "", int64(0)
	for _, g := range a.games {
		if g.Hidden {
			continue
		}
		n++
		if at := a.settings.Played[g.ID]; at > lastAt {
			last, lastAt = g.Name, at
		}
	}
	tip := appName
	if a.games != nil {
		tip += fmt.Sprintf(" · %d jeux", n)
	}
	if last != "" {
		tip += "\nDernier lancé : " + last
	}
	if newVersion != "" {
		tip += "\nNouvelle version : " + newVersion
		if ready {
			tip += " (prête à installer)"
		}
	}
	return tip
}

func (a *app) updateTrayTip() { a.tray.SetTip(a.trayTip()) }

// trayMenu : menu du clic droit sur l'icône. Sur le thread de la fenêtre.
func (a *app) trayMenu() {
	items := []win.MenuItem{{ID: 1, Text: "Ouvrir " + appName}, {ID: 2, Text: "Mode console"}}
	switch v, ready := a.latestUpdate(); {
	case ready:
		items = append(items, win.MenuItem{ID: 5, Text: "Installer la version " + v})
	case v != "":
		items = append(items, win.MenuItem{ID: 4, Text: "Nouvelle version " + v + "…"})
	}
	items = append(items, win.MenuItem{}, win.MenuItem{ID: 3, Text: "Quitter"})
	switch win.PopupMenu(a.hwnd(), items) {
	case 1:
		a.showWindow()
	case 2:
		a.showWindow()
		a.eval("onConsoleRequested", nil)
	case 3:
		a.quit()
	case 4:
		a.showWindow()
		a.eval("onShowUpdate", nil) // Paramètres > À propos
	case 5:
		a.applyUpdate()
	}
}

// updateAwake : pas de mise en veille en mode console, fenêtre visible (ni réduite ni
// cachée, donc pas pendant une partie lancée avec la réduction automatique). Sur le
// thread de la fenêtre.
func (a *app) updateAwake() {
	if a.awake == nil {
		return
	}
	s := a.system()
	on := s.KeepAwake && a.full.On() && win.State(a.hwnd()) != win.StateMinimized
	a.awake.Set(on, s.KeepScreenOn)
}

// applySystem met en place les paramètres « Système » : au démarrage et à l'enregistrement.
func (a *app) applySystem() error {
	s := a.system()
	a.tray.Show(s.Tray, false)
	a.updateTrayTip()
	a.updateAwake()
	return win.SetAutostart(s.Autostart)
}
