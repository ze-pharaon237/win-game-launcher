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
		VisibilityChanged: a.updateAwake,
	}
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
// programme qui reçoit un raccourci global à passer au premier plan.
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
		if a.hideOnMinimize() {
			a.hideWindow() // dans la zone de notification plutôt que la barre des tâches
			return nil
		}
		win.Minimize(hwnd)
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

// setShowHotkey change le raccourci global « afficher la fenêtre » (vide : aucun).
func (a *app) setShowHotkey(text string) error {
	var k win.Hotkey
	if text != "" {
		s, err := config.ParseShortcut(text)
		if err != nil {
			return err
		}
		k = win.Hotkey{Mods: s.Mods, Key: s.VK, Name: s.String()}
	}
	return a.hotkeys.Set(k)
}

// trayTip : texte au survol de l'icône, avec le nombre de jeux et le dernier lancé.
func (a *app) trayTip() string {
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
	return tip
}

func (a *app) updateTrayTip() { a.tray.SetTip(a.trayTip()) }

// trayMenu : menu du clic droit sur l'icône. Sur le thread de la fenêtre.
func (a *app) trayMenu() {
	switch win.PopupMenu(a.hwnd(), []win.MenuItem{
		{ID: 1, Text: "Ouvrir " + appName}, {ID: 2, Text: "Mode console"}, {}, {ID: 3, Text: "Quitter"},
	}) {
	case 1:
		a.showWindow()
	case 2:
		a.showWindow()
		a.eval("onConsoleRequested", nil)
	case 3:
		a.quit()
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
