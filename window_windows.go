package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Fenêtre sans barre de titre : l'en-tête de l'appli la remplace (déplacer,
// double-clic pour agrandir, boutons réduire / agrandir / fermer).
//
// On garde le cadre de Windows (ombre, coins arrondis de Windows 11, bords de
// redimensionnement, ancrage sur les côtés de l'écran) et on retire seulement
// la barre de titre : en répondant à WM_NCCALCSIZE, la zone de la page remonte
// jusqu'en haut de la fenêtre. Le bord du haut, recouvert par la page, est
// redimensionné depuis l'interface (goWindow("resize-top")).

var (
	procCallWindowProcW = user32.NewProc("CallWindowProcW")
	procIsZoomed        = user32.NewProc("IsZoomed")
	procShowWindow      = user32.NewProc("ShowWindow")
	procPostMessageW    = user32.NewProc("PostMessageW")
	procReleaseCapture  = user32.NewProc("ReleaseCapture")

	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
)

const (
	gwlpWndProc       = -4
	wmSize            = 0x0005
	wmClose           = 0x0010
	wmNcCalcSize      = 0x0083
	wmNcLButtonDown   = 0x00A1
	sizeRestored      = 0
	sizeMinimized     = 1
	sizeMaximized     = 2
	swMinimize        = 6
	swShowMinNoActive = 7
	swMaximize        = 3
	swRestore         = 9
)

// Zones de la fenêtre (WM_NCHITTEST) utilisées pour déplacer ou redimensionner.
var frameHits = map[string]uintptr{
	"drag":            2,  // HTCAPTION
	"resize-top":      12, // HTTOP
	"resize-topleft":  13, // HTTOPLEFT
	"resize-topright": 14, // HTTOPRIGHT
}

var (
	frameApp      *app
	frameOrigProc uintptr
	frameState    = -1 // dernier état envoyé à l'interface : sizeRestored, sizeMinimized, sizeMaximized (-1 : jamais)
)

// setupFrame retire la barre de titre. À appeler une fois, sur le thread de la fenêtre.
func (a *app) setupFrame() {
	hwnd := uintptr(a.w.Window())
	if hwnd == 0 {
		return
	}
	frameApp = a
	idx := int32(gwlpWndProc)
	frameOrigProc, _, _ = procSetWindowLongPtrW.Call(hwnd, uintptr(idx), windows.NewCallback(frameWndProc))
	// Recalcule le cadre tout de suite.
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
}

func frameWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	a := frameApp
	if a == nil {
		r, _, _ := procCallWindowProcW.Call(frameOrigProc, hwnd, msg, wp, lp)
		return r
	}
	switch {
	case msg == msgTaskbarCreated && msg != 0:
		a.tray.show(a.system().Tray, true) // l'Explorateur a redémarré : l'icône est à remettre
	case msg == msgShowInstance && msg != 0 && uint32(wp) == instanceKey:
		a.showWindow() // GameLauncher.exe relancé alors qu'il tournait déjà
		return 0
	}
	switch msg {
	case wmTrayIcon:
		switch lp & 0xFFFF {
		case wmLButtonUp:
			a.showWindow()
		case wmRButtonUp, wmContextMenu:
			a.trayMenu(hwnd)
		}
		return 0
	case wmClose:
		if a.hideOnClose() {
			a.hideWindow()
			return 0
		}
	case wmShowWindow:
		procPostMessageW.Call(hwnd, wmAwakeCheck, 0, 0)
	case wmAwakeCheck:
		a.updateAwake()
		return 0
	case wmNcCalcSize:
		if wp != 0 {
			// lp pointe sur NCCALCSIZE_PARAMS, dont le premier rectangle est la future zone de la page.
			r := *(**winRect)(unsafe.Pointer(&lp)) // adresse fournie par Windows
			before := *r
			procCallWindowProcW.Call(frameOrigProc, hwnd, msg, wp, lp) // bords gauche, droit, bas : ceux de Windows
			r.Top = before.Top                                         // pas de barre de titre
			if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed != 0 {
				// Fenêtre agrandie : Windows la fait déborder de l'écran de l'épaisseur du
				// cadre ; on rentre le haut d'autant, comme les côtés.
				r.Top += r.Left - before.Left
			}
			return 0
		}
	case wmSize:
		// Réduite : l'interface ignore clavier et manette (la fenêtre peut garder le focus).
		if st := int(wp); st <= sizeMaximized {
			a.sendWindowState(st)
			procPostMessageW.Call(hwnd, wmAwakeCheck, 0, 0)
		}
	}
	r, _, _ := procCallWindowProcW.Call(frameOrigProc, hwnd, msg, wp, lp)
	return r
}

// windowAction : boutons et zones de l'en-tête. Le déplacement et le
// redimensionnement sont confiés à Windows (comme un clic sur une vraie barre de
// titre) par un message posté, pour ne pas bloquer l'appel venu de la page.
func (a *app) windowAction(action string) error {
	hwnd := uintptr(a.w.Window())
	switch action {
	case "minimize":
		if a.hideOnMinimize() {
			a.hideWindow() // dans la zone de notification plutôt que la barre des tâches
			return nil
		}
		// Si un autre programme (le jeu qui vient d'être lancé) est déjà au premier plan, on
		// réduit sans activer de fenêtre : SW_MINIMIZE activerait la suivante (Steam…) à sa place.
		if fg, _, _ := procGetForegroundWindow.Call(); fg != hwnd {
			procShowWindow.Call(hwnd, swShowMinNoActive)
		} else {
			procShowWindow.Call(hwnd, swMinimize)
		}
	case "maximize":
		if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed != 0 {
			procShowWindow.Call(hwnd, swRestore)
		} else {
			procShowWindow.Call(hwnd, swMaximize)
		}
	case "close":
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	default:
		hit, ok := frameHits[action]
		if !ok {
			return fmt.Errorf("action de fenêtre inconnue : %s", action)
		}
		if a.full.on {
			return nil // plein écran : ni déplacement ni redimensionnement
		}
		procReleaseCapture.Call()
		procPostMessageW.Call(hwnd, wmNcLButtonDown, hit, 0)
	}
	return nil
}

// windowMaximized indique si la fenêtre est agrandie (pour l'icône du bouton).
func (a *app) windowMaximized() bool {
	zoomed, _, _ := procIsZoomed.Call(uintptr(a.w.Window()))
	return zoomed != 0
}

// allowForeground laisse n'importe quel programme passer au premier plan. Appelé
// juste avant de lancer un jeu : un jeu Steam, Epic ou Windows est démarré par
// son launcher ou l'Explorateur, pas par l'appli, et Windows lui refuserait
// sinon le premier plan (la fenêtre de l'appli garderait le focus).
func allowForeground() {
	procAllowSetForegroundWindow.Call(uintptr(^uint32(0))) // ASFW_ANY
}
