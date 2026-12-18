package main

import (
	"fmt"
	"hash/fnv"
	"os"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Paramètres « Système » : icône dans la zone de notification (à côté de l'horloge),
// fenêtre cachée plutôt que fermée ou réduite, démarrage avec Windows, pas de mise en
// veille en mode console. Plus une seule instance de l'appli par dossier : avec la
// fenêtre cachée, relancer GameLauncher.exe la fait réapparaître au lieu d'en ouvrir une
// deuxième.

var (
	procShellNotifyIconW       = shell32.NewProc("Shell_NotifyIconW")
	procLoadImageW             = user32.NewProc("LoadImageW")
	procGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	procCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32.NewProc("AppendMenuW")
	procSetMenuDefaultItem     = user32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32.NewProc("DestroyMenu")
	procGetCursorPos           = user32.NewProc("GetCursorPos")
	procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	procIsWindowVisible        = user32.NewProc("IsWindowVisible")
	procGetModuleHandleW       = kernel32.NewProc("GetModuleHandleW")
	procSetThreadExecState     = kernel32.NewProc("SetThreadExecutionState")
)

const (
	wmNull        = 0x0000
	wmShowWindow  = 0x0018
	wmContextMenu = 0x007B
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmTrayIcon    = 0x8000 + 10 // WM_APP + 10 : clics sur l'icône de notification
	wmAwakeCheck  = 0x8000 + 11 // WM_APP + 11 : revoir l'anti-veille après un changement de la fenêtre
	swHide        = 0

	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	mfString      = 0x0
	mfSeparator   = 0x800
	tpmRightBtn   = 0x2
	tpmReturnCmd  = 0x100
	hwndBroadcast = 0xFFFF

	esContinuous      = 0x80000000
	esSystemRequired  = 0x1
	esDisplayRequired = 0x2

	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "GameLauncher"
	// autostartArg : ajouté à la commande du registre, pour savoir qu'on démarre avec Windows.
	autostartArg = "--autostart"
)

// notifyIconData reprend NOTIFYICONDATAW (976 octets en 64 bits).
type notifyIconData struct {
	Size             uint32
	Wnd              uintptr
	ID               uint32
	Flags            uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State            uint32
	StateMask        uint32
	Info             [256]uint16
	TimeoutOrVersion uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUIDItem         windows.GUID
	BalloonIcon      uintptr
}

// Messages enregistrés : « TaskbarCreated » quand l'Explorateur redémarre (l'icône est
// alors à remettre), et celui d'une deuxième instance qui demande d'afficher la fenêtre.
var (
	msgTaskbarCreated = registerMessage("TaskbarCreated")
	msgShowInstance   = registerMessage("GameLauncher.ShowWindow")
	instanceKey       uint32 // dossier de l'appli (haché) : seule l'instance de ce dossier répond
)

func registerMessage(name string) uintptr {
	m, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
	return m
}

// ---------- Une seule instance ----------

// otherInstance indique si l'appli tourne déjà depuis ce dossier. Si oui, et si on n'est
// pas lancé au démarrage de Windows, sa fenêtre est priée de réapparaître.
func otherInstance(exeDir string, autostart bool) bool {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(exeDir)))
	instanceKey = h.Sum32()
	name := fmt.Sprintf(`Local\GameLauncher-%08x`, instanceKey)
	_, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
	if err != windows.ERROR_ALREADY_EXISTS {
		return false // le mutex reste ouvert jusqu'à la fin du programme
	}
	if !autostart {
		allowForeground() // l'autre instance a le droit de passer au premier plan
		procPostMessageW.Call(hwndBroadcast, msgShowInstance, uintptr(instanceKey), 0)
	}
	return true
}

// ---------- Fenêtre cachée ----------

var windowStateMu sync.Mutex

// sendWindowState prévient l'interface quand la fenêtre est réduite ou cachée (clavier
// et manette ignorés), ou de nouveau visible.
func (a *app) sendWindowState(st int) {
	windowStateMu.Lock()
	changed := st != frameState
	frameState = st
	windowStateMu.Unlock()
	if changed {
		a.eval("onWindowState", map[string]bool{"maximized": st == sizeMaximized, "minimized": st == sizeMinimized})
	}
}

// currentWindowState : sizeMinimized pour une fenêtre réduite ou cachée.
func currentWindowState(hwnd uintptr) int {
	if vis, _, _ := procIsWindowVisible.Call(hwnd); vis == 0 {
		return sizeMinimized
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		return sizeMinimized
	}
	if zoomed, _, _ := procIsZoomed.Call(hwnd); zoomed != 0 {
		return sizeMaximized
	}
	return sizeRestored
}

// hideWindow cache la fenêtre dans la zone de notification.
func (a *app) hideWindow() {
	hwnd := uintptr(a.w.Window())
	procShowWindow.Call(hwnd, swHide)
	a.sendWindowState(sizeMinimized)
	logInfo("app", "", "fenêtre cachée dans la zone de notification")
}

func (a *app) system() SystemSettings {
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
	procPostMessageW.Call(uintptr(a.w.Window()), wmClose, 0, 0)
}

// ---------- Icône de notification ----------

type trayIcon struct {
	mu    sync.Mutex
	hwnd  uintptr
	shown bool
	tip   string
}

func (t *trayIcon) data(flags uint32) *notifyIconData {
	d := &notifyIconData{Wnd: t.hwnd, ID: 1, Flags: flags, CallbackMessage: wmTrayIcon}
	d.Size = uint32(unsafe.Sizeof(*d))
	if flags&nifIcon != 0 {
		// Icône de l'exe (ressource n° 1), à la taille des petites icônes de Windows.
		mod, _, _ := procGetModuleHandleW.Call(0)
		cx, _, _ := procGetSystemMetrics.Call(49) // SM_CXSMICON
		cy, _, _ := procGetSystemMetrics.Call(50) // SM_CYSMICON
		d.Icon, _, _ = procLoadImageW.Call(mod, 1, 1 /* IMAGE_ICON */, cx, cy, 0x8000 /* LR_SHARED */)
	}
	if flags&nifTip != 0 {
		tip, _ := windows.UTF16FromString(t.tip)
		if len(tip) > len(d.Tip) {
			tip = append(tip[:len(d.Tip)-1], 0)
		}
		copy(d.Tip[:], tip)
	}
	return d
}

func (t *trayIcon) call(op uintptr, d *notifyIconData) bool {
	ok, _, _ := procShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(d)))
	return ok != 0
}

// show affiche ou retire l'icône. readd la remet après un redémarrage de l'Explorateur.
func (t *trayIcon) show(on, readd bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case on && (!t.shown || readd):
		if !t.call(nimAdd, t.data(nifMessage|nifIcon|nifTip)) && !readd {
			logWarn("app", "", "icône de la zone de notification : Windows l'a refusée")
			return
		}
		t.shown = true
	case !on && t.shown:
		t.call(nimDelete, t.data(0))
		t.shown = false
	}
}

func (t *trayIcon) setTip(tip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tip = tip
	if t.shown {
		t.call(nimModify, t.data(nifTip))
	}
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
	tip := "Game Launcher"
	if a.games != nil {
		tip += fmt.Sprintf(" · %d jeux", n)
	}
	if last != "" {
		tip += "\nDernier lancé : " + last
	}
	return tip
}

func (a *app) updateTrayTip() { a.tray.setTip(a.trayTip()) }

// trayMenu : menu du clic droit sur l'icône. Sur le thread de la fenêtre.
func (a *app) trayMenu(hwnd uintptr) {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)
	items := []struct {
		id   uintptr
		text string
	}{{1, "Ouvrir Game Launcher"}, {2, "Mode console"}, {0, ""}, {3, "Quitter"}}
	for _, it := range items {
		if it.id == 0 {
			procAppendMenuW.Call(menu, mfSeparator, 0, 0)
			continue
		}
		procAppendMenuW.Call(menu, mfString, it.id, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(it.text))))
	}
	procSetMenuDefaultItem.Call(menu, 1, 0)
	var pt winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Sans premier plan, le menu ne se fermerait pas en cliquant ailleurs.
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightBtn|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
	switch cmd {
	case 1:
		a.showWindow()
	case 2:
		a.showWindow()
		a.eval("onConsoleRequested", nil)
	case 3:
		a.quit()
	}
}

// ---------- Démarrage avec Windows ----------

// setAutostart ajoute ou retire GameLauncher.exe des programmes lancés à l'ouverture de
// session (registre de l'utilisateur, sans droits d'administrateur).
func setAutostart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("démarrage avec Windows : registre inaccessible : %v", err)
	}
	defer k.Close()
	if on {
		cmd := `"` + exe + `" ` + autostartArg
		if cur, _, err := k.GetStringValue(runValue); err == nil && cur == cmd {
			return nil
		}
		if err := k.SetStringValue(runValue, cmd); err != nil {
			return fmt.Errorf("démarrage avec Windows : %v", err)
		}
		logInfo("app", cmd, "démarrage avec Windows activé")
		return nil
	}
	if err := k.DeleteValue(runValue); err == nil {
		logInfo("app", "", "démarrage avec Windows désactivé")
	} else if err != registry.ErrNotExist {
		return fmt.Errorf("démarrage avec Windows : %v", err)
	}
	return nil
}

// startedWithWindows : lancé par le registre à l'ouverture de session.
func startedWithWindows() bool {
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(arg, autostartArg) {
			return true
		}
	}
	return false
}

// ---------- Pas de mise en veille en mode console ----------

// keepAwake garde le PC (et l'écran) éveillés. SetThreadExecutionState vaut pour le thread
// qui l'appelle, tant qu'il vit : un thread lui est réservé.
type keepAwake struct{ ch chan uint32 }

func startKeepAwake() *keepAwake {
	k := &keepAwake{ch: make(chan uint32, 8)}
	go func() {
		runtime.LockOSThread()
		cur := uint32(0)
		for flags := range k.ch {
			if flags == cur {
				continue
			}
			procSetThreadExecState.Call(uintptr(esContinuous | flags))
			cur = flags
			switch {
			case flags == 0:
				logInfo("app", "", "mise en veille de nouveau permise")
			case flags&esDisplayRequired != 0:
				logInfo("app", "", "mode console : pas de mise en veille, écran allumé")
			default:
				logInfo("app", "", "mode console : pas de mise en veille")
			}
		}
	}()
	return k
}

// updateAwake : en mode console, fenêtre visible (ni réduite ni cachée, donc pas pendant
// une partie lancée avec la réduction automatique). Sur le thread de la fenêtre.
func (a *app) updateAwake() {
	if a.awake == nil {
		return
	}
	s := a.system()
	flags := uint32(0)
	if s.KeepAwake && a.full.on && currentWindowState(uintptr(a.w.Window())) != sizeMinimized {
		flags = esSystemRequired
		if s.KeepScreenOn {
			flags |= esDisplayRequired
		}
	}
	a.awake.ch <- flags
}

// applySystem met en place les paramètres « Système » : au démarrage et à l'enregistrement.
func (a *app) applySystem() error {
	s := a.system()
	a.tray.show(s.Tray, false)
	a.updateTrayTip()
	a.updateAwake()
	return setAutostart(s.Autostart)
}
