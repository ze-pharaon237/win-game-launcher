package win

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
	procIsIconic        = user32.NewProc("IsIconic")
	procIsWindowVisible = user32.NewProc("IsWindowVisible")
	procShowWindow      = user32.NewProc("ShowWindow")
	procPostMessageW    = user32.NewProc("PostMessageW")
	procReleaseCapture  = user32.NewProc("ReleaseCapture")

	procGetForegroundWindow      = user32.NewProc("GetForegroundWindow")
	procAllowSetForegroundWindow = user32.NewProc("AllowSetForegroundWindow")
)

const (
	gwlpWndProc        = -4
	wmNull             = 0x0000
	wmSize             = 0x0005
	wmClose            = 0x0010
	wmWindowPosChanged = 0x0047
	wmContextMenu      = 0x007B
	wmNcCalcSize       = 0x0083
	wmNcLButtonDown    = 0x00A1
	wmLButtonUp        = 0x0202
	wmRButtonUp        = 0x0205
	wmTrayIcon         = 0x8000 + 10 // WM_APP + 10 : clics sur l'icône de notification
	wmVisibilityCheck  = 0x8000 + 11 // WM_APP + 11 : la fenêtre a changé (anti-veille à revoir)
	swHide             = 0
	swShow             = 5
	swMinimize         = 6
	swShowMinNoActive  = 7
	swMaximize         = 3
	swRestore          = 9
)

// États de la fenêtre, comme ceux de WM_SIZE.
const (
	StateRestored  = 0
	StateMinimized = 1 // réduite ou cachée
	StateMaximized = 2
)

// Zones de la fenêtre (WM_NCHITTEST) utilisées pour déplacer ou redimensionner.
var frameHits = map[string]uintptr{
	"drag":            2,  // HTCAPTION
	"resize-top":      12, // HTTOP
	"resize-topleft":  13, // HTTOPLEFT
	"resize-topright": 14, // HTTOPRIGHT
}

// FrameEvents : ce que la fenêtre signale à l'appli. Chaque fonction est appelée
// sur le thread de la fenêtre ; une fonction nil est ignorée.
type FrameEvents struct {
	TaskbarCreated    func()          // l'Explorateur a redémarré : l'icône de notification est à remettre
	ShowRequested     func()          // ngblays-game-launcher.exe relancé alors qu'il tournait déjà (voir OtherInstance)
	TrayClick         func()          // clic gauche sur l'icône de notification
	TrayMenu          func()          // clic droit sur l'icône de notification
	CloseRequested    func() bool     // bouton × ou Alt+F4 ; true : l'appli s'en charge (fenêtre cachée), pas de fermeture
	StateChanged      func(state int) // réduite, agrandie ou restaurée (StateMinimized…)
	VisibilityChanged func()          // fenêtre montrée, cachée, réduite ou restaurée
	FrameActionDone   func()          // fin d'un clic sur le cadre (déplacement, redimensionnement)
}

var (
	frameEvents   *FrameEvents
	frameOrigProc uintptr
)

// SetupFrame retire la barre de titre et branche les événements de la fenêtre.
// À appeler une fois, sur le thread de la fenêtre.
func SetupFrame(hwnd uintptr, ev FrameEvents) {
	if hwnd == 0 {
		return
	}
	frameEvents = &ev
	idx := int32(gwlpWndProc)
	frameOrigProc, _, _ = procSetWindowLongPtrW.Call(hwnd, uintptr(idx), windows.NewCallback(frameWndProc))
	// Recalcule le cadre tout de suite.
	procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
}

func call(f func()) {
	if f != nil {
		f()
	}
}

func frameWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	ev := frameEvents
	if ev == nil {
		r, _, _ := procCallWindowProcW.Call(frameOrigProc, hwnd, msg, wp, lp)
		return r
	}
	switch {
	case msg == msgTaskbarCreated && msg != 0:
		call(ev.TaskbarCreated)
	case msg == msgShowInstance && msg != 0 && uint32(wp) == instanceKey:
		call(ev.ShowRequested)
		return 0
	}
	switch msg {
	case wmTrayIcon:
		switch lp & 0xFFFF {
		case wmLButtonUp:
			call(ev.TrayClick)
		case wmRButtonUp, wmContextMenu:
			call(ev.TrayMenu)
		}
		return 0
	case wmClose:
		if ev.CloseRequested != nil && ev.CloseRequested() {
			return 0
		}
	case wmNcLButtonDown:
		// Clic sur le cadre ou sur l'en-tête (BeginFrameAction) : Windows ne rend la main qu'une
		// fois le bouton relâché. go-webview2 a donné le focus à la fenêtre et non à la page, qui
		// ne reçoit plus le clavier ni la manette : l'appli le lui rend.
		r, _, _ := procCallWindowProcW.Call(frameOrigProc, hwnd, msg, wp, lp)
		call(ev.FrameActionDone)
		return r
	case wmWindowPosChanged:
		// Fenêtre montrée ou cachée. Envoyé une fois le changement fait (WM_SHOWWINDOW arrive
		// avant) : même quand ShowWindow vient d'un autre thread (raccourci global), la
		// vérification voit le nouvel état.
		if pos := *(**winWindowPos)(unsafe.Pointer(&lp)); pos.Flags&(swpShowWindow|swpHideWindow) != 0 { // adresse fournie par Windows
			procPostMessageW.Call(hwnd, wmVisibilityCheck, 0, 0)
		}
	case wmVisibilityCheck:
		call(ev.VisibilityChanged)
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
		if st := int(wp); st <= StateMaximized {
			if ev.StateChanged != nil {
				ev.StateChanged(st)
			}
			procPostMessageW.Call(hwnd, wmVisibilityCheck, 0, 0)
		}
	}
	r, _, _ := procCallWindowProcW.Call(frameOrigProc, hwnd, msg, wp, lp)
	return r
}

// winWindowPos reprend WINDOWPOS.
type winWindowPos struct {
	Hwnd, InsertAfter uintptr
	X, Y, Cx, Cy      int32
	Flags             uint32
}

const (
	swpShowWindow = 0x0040
	swpHideWindow = 0x0080
)

// IsForeground indique si la fenêtre est au premier plan.
func IsForeground(hwnd uintptr) bool {
	fg, _, _ := procGetForegroundWindow.Call()
	return fg == hwnd
}

// Minimize réduit la fenêtre. Si un autre programme (le jeu qui vient d'être
// lancé) est déjà au premier plan, on réduit sans activer de fenêtre :
// SW_MINIMIZE activerait la suivante (Steam…) à sa place.
func Minimize(hwnd uintptr) {
	if fg, _, _ := procGetForegroundWindow.Call(); fg != hwnd {
		procShowWindow.Call(hwnd, swShowMinNoActive)
	} else {
		procShowWindow.Call(hwnd, swMinimize)
	}
}

// MinimizeNoActivate réduit la fenêtre sans en activer une autre.
func MinimizeNoActivate(hwnd uintptr) { procShowWindow.Call(hwnd, swShowMinNoActive) }

// ToggleMaximize agrandit la fenêtre, ou la remet à sa taille si elle l'est déjà.
func ToggleMaximize(hwnd uintptr) {
	if IsMaximized(hwnd) {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swMaximize)
	}
}

// IsMaximized indique si la fenêtre est agrandie.
func IsMaximized(hwnd uintptr) bool {
	zoomed, _, _ := procIsZoomed.Call(hwnd)
	return zoomed != 0
}

// Close demande la fermeture de la fenêtre, comme le bouton × (CloseRequested est appelé).
func Close(hwnd uintptr) { procPostMessageW.Call(hwnd, wmClose, 0, 0) }

// Hide cache la fenêtre (elle reste dans la zone de notification si l'icône est affichée).
func Hide(hwnd uintptr) { procShowWindow.Call(hwnd, swHide) }

// Show fait réapparaître la fenêtre (même réduite ou cachée) et la met au premier
// plan. Renvoie false si Windows a refusé le premier plan.
func Show(hwnd uintptr) bool {
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swShow) // aussi quand elle est cachée dans la zone de notification
	}
	ok, _, _ := procSetForegroundWindow.Call(hwnd)
	return ok != 0
}

// State : StateMinimized pour une fenêtre réduite ou cachée, sinon StateMaximized ou StateRestored.
func State(hwnd uintptr) int {
	if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
		return StateMinimized
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		return StateMinimized
	}
	if IsMaximized(hwnd) {
		return StateMaximized
	}
	return StateRestored
}

// IsFrameAction indique si action est une zone de l'en-tête (drag, resize-top…).
func IsFrameAction(action string) bool {
	_, ok := frameHits[action]
	return ok
}

// BeginFrameAction confie à Windows le déplacement ou le redimensionnement de la
// fenêtre (comme un clic sur une vraie barre de titre), par un message posté pour
// ne pas bloquer l'appel venu de la page.
func BeginFrameAction(hwnd uintptr, action string) error {
	hit, ok := frameHits[action]
	if !ok {
		return fmt.Errorf("action de fenêtre inconnue : %s", action)
	}
	procReleaseCapture.Call()
	procPostMessageW.Call(hwnd, wmNcLButtonDown, hit, 0)
	return nil
}

// AllowForeground laisse n'importe quel programme passer au premier plan. Appelé
// juste avant de lancer un jeu : un jeu Steam, Epic ou Windows est démarré par
// son launcher ou l'Explorateur, pas par l'appli, et Windows lui refuserait
// sinon le premier plan (la fenêtre de l'appli garderait le focus).
func AllowForeground() {
	procAllowSetForegroundWindow.Call(uintptr(^uint32(0))) // ASFW_ANY
}
