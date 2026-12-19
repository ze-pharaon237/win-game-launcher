package win

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"gamelauncher/internal/logging"
)

// Icône dans la zone de notification (à côté de l'horloge) et son menu. Les clics
// arrivent par la fenêtre (FrameEvents.TrayClick et TrayMenu).

var (
	procShellNotifyIconW   = shell32.NewProc("Shell_NotifyIconW")
	procLoadImageW         = user32.NewProc("LoadImageW")
	procGetSystemMetrics   = user32.NewProc("GetSystemMetrics")
	procCreatePopupMenu    = user32.NewProc("CreatePopupMenu")
	procAppendMenuW        = user32.NewProc("AppendMenuW")
	procSetMenuDefaultItem = user32.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu     = user32.NewProc("TrackPopupMenu")
	procDestroyMenu        = user32.NewProc("DestroyMenu")
	procGetCursorPos       = user32.NewProc("GetCursorPos")
	procGetModuleHandleW   = kernel32.NewProc("GetModuleHandleW")
)

const (
	nimAdd     = 0
	nimModify  = 1
	nimDelete  = 2
	nifMessage = 0x1
	nifIcon    = 0x2
	nifTip     = 0x4

	mfString     = 0x0
	mfSeparator  = 0x800
	tpmRightBtn  = 0x2
	tpmReturnCmd = 0x100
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

// Tray : l'icône de la zone de notification d'une fenêtre.
type Tray struct {
	mu    sync.Mutex
	hwnd  uintptr
	shown bool
	tip   string
}

// NewTray prépare l'icône de la fenêtre hwnd, sans l'afficher.
func NewTray(hwnd uintptr) *Tray { return &Tray{hwnd: hwnd} }

func (t *Tray) data(flags uint32) *notifyIconData {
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

func (t *Tray) call(op uintptr, d *notifyIconData) bool {
	ok, _, _ := procShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(d)))
	return ok != 0
}

// Show affiche ou retire l'icône. readd la remet après un redémarrage de l'Explorateur.
func (t *Tray) Show(on, readd bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	switch {
	case on && (!t.shown || readd):
		if !t.call(nimAdd, t.data(nifMessage|nifIcon|nifTip)) && !readd {
			logging.Warn("app", "", "icône de la zone de notification : Windows l'a refusée")
			return
		}
		t.shown = true
	case !on && t.shown:
		t.call(nimDelete, t.data(0))
		t.shown = false
	}
}

// SetTip change le texte affiché au survol de l'icône.
func (t *Tray) SetTip(tip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.tip = tip
	if t.shown {
		t.call(nimModify, t.data(nifTip))
	}
}

// MenuItem : un élément du menu de l'icône. ID 0 : séparateur.
type MenuItem struct {
	ID   int
	Text string
}

// PopupMenu affiche un menu à l'emplacement de la souris et renvoie l'ID de
// l'élément choisi (0 si aucun). Le premier élément est en gras (par défaut).
// Sur le thread de la fenêtre hwnd.
func PopupMenu(hwnd uintptr, items []MenuItem) int {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(menu)
	for _, it := range items {
		if it.ID == 0 {
			procAppendMenuW.Call(menu, mfSeparator, 0, 0)
			continue
		}
		procAppendMenuW.Call(menu, mfString, uintptr(it.ID), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(it.Text))))
	}
	if len(items) > 0 {
		procSetMenuDefaultItem.Call(menu, uintptr(items[0].ID), 0)
	}
	var pt winPoint
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// Sans premier plan, le menu ne se fermerait pas en cliquant ailleurs.
	procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmRightBtn|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, hwnd, 0)
	procPostMessageW.Call(hwnd, wmNull, 0, 0)
	return int(cmd)
}
