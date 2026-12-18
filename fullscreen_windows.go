package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Plein écran : la fenêtre perd sa bordure et couvre tout l'écran où elle se
// trouve (pas de changement de résolution). On garde sa position d'avant pour
// la retrouver en sortant. Appelé depuis l'interface, donc sur le thread de la fenêtre.

var (
	user32                  = windows.NewLazySystemDLL("user32.dll")
	procGetWindowLongPtrW   = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW   = user32.NewProc("SetWindowLongPtrW")
	procGetWindowPlacement  = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement  = user32.NewProc("SetWindowPlacement")
	procMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	procGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	procSetWindowPos        = user32.NewProc("SetWindowPos")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
)

const (
	gwlStyle                = -16
	wsOverlappedWindow      = 0x00CF0000
	monitorDefaultToNearest = 2
	swpNoSize               = 0x0001
	swpNoMove               = 0x0002
	swpNoZOrder             = 0x0004
	swpFrameChanged         = 0x0020
	swpNoOwnerZOrder        = 0x0200
)

type winPoint struct{ X, Y int32 }
type winRect struct{ Left, Top, Right, Bottom int32 }

// windowPlacement reprend WINDOWPLACEMENT.
type windowPlacement struct {
	Length  uint32
	Flags   uint32
	ShowCmd uint32
	MinPos  winPoint
	MaxPos  winPoint
	Normal  winRect
}

// monitorInfo reprend MONITORINFO.
type monitorInfo struct {
	Size    uint32
	Monitor winRect
	Work    winRect
	Flags   uint32
}

type fullscreenState struct {
	on        bool
	placement windowPlacement
}

// setFullscreen passe la fenêtre en plein écran ou la remet comme avant.
// Renvoie l'état obtenu.
func (a *app) setFullscreen(on bool) bool {
	hwnd := uintptr(a.w.Window())
	if hwnd == 0 || on == a.full.on {
		return a.full.on
	}
	idx := int32(gwlStyle)
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, uintptr(idx))

	if on {
		a.full.placement = windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{}))}
		ok, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&a.full.placement)))
		mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
		mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		ok2, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
		if ok == 0 || ok2 == 0 {
			logWarn("app", "", "plein écran impossible : écran introuvable")
			return false
		}
		r := mi.Monitor
		procSetWindowLongPtrW.Call(hwnd, uintptr(idx), style&^wsOverlappedWindow)
		procSetWindowPos.Call(hwnd, 0, uintptr(r.Left), uintptr(r.Top),
			uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top), swpNoOwnerZOrder|swpFrameChanged)
		procSetForegroundWindow.Call(hwnd)
	} else {
		procSetWindowLongPtrW.Call(hwnd, uintptr(idx), style|wsOverlappedWindow)
		procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&a.full.placement)))
		procSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoOwnerZOrder|swpFrameChanged)
	}
	a.full.on = on
	logInfo("app", "", "plein écran=%v", on)
	a.updateAwake()
	return on
}
