package main

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Raccourci global « afficher la fenêtre » : RegisterHotKey, sur un thread à
// part qui ne fait que l'attendre. Windows envoie WM_HOTKEY à ce thread même
// quand la fenêtre est réduite ou qu'un autre programme est au premier plan.

var (
	procRegisterHotKey     = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey   = user32.NewProc("UnregisterHotKey")
	procGetMessageW        = user32.NewProc("GetMessageW")
	procPeekMessageW       = user32.NewProc("PeekMessageW")
	procPostThreadMessageW = user32.NewProc("PostThreadMessageW")
	procIsIconic           = user32.NewProc("IsIconic")
)

const (
	wmHotkey              = 0x0312
	wmAppHotkeyChange     = 0x8000 + 1 // WM_APP + 1 : changer de raccourci
	hotkeyID              = 1
	swShow                = 5
	errHotkeyAlreadyTaken = 1409 // ERROR_HOTKEY_ALREADY_REGISTERED
)

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
	Private uint32
}

type hotkeyRequest struct {
	text string
	done chan error
}

type hotkeys struct {
	tid  uint32
	reqs chan hotkeyRequest
}

// startHotkeys démarre le thread des raccourcis globaux. show est appelé (sur
// ce thread) à chaque appui.
func startHotkeys(show func()) *hotkeys {
	h := &hotkeys{reqs: make(chan hotkeyRequest, 1)}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread() // RegisterHotKey et WM_HOTKEY sont liés à ce thread
		h.tid = windows.GetCurrentThreadId()
		var m winMsg
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // crée la file de messages du thread
		close(ready)
		current := ""
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			switch m.Message {
			case wmHotkey:
				if m.WParam == hotkeyID {
					show()
				}
			case wmAppHotkeyChange:
				for {
					select {
					case req := <-h.reqs:
						err := registerHotkey(current, req.text)
						if err == nil {
							current = req.text
						}
						req.done <- err
						continue
					default:
					}
					break
				}
			}
		}
	}()
	<-ready
	return h
}

// registerHotkey remplace l'ancien raccourci par le nouveau (vide : aucun). Si
// le nouveau est refusé, l'ancien est remis.
func registerHotkey(old, text string) error {
	if old == text {
		return nil
	}
	procUnregisterHotKey.Call(0, hotkeyID)
	if text == "" {
		return nil
	}
	err := registerOne(text)
	if err != nil && old != "" {
		_ = registerOne(old)
	}
	return err
}

func registerOne(text string) error {
	s, err := parseShortcut(text)
	if err != nil {
		return err
	}
	r, _, e := procRegisterHotKey.Call(0, hotkeyID, uintptr(s.mods|modNoRepeat), uintptr(s.vk))
	if r != 0 {
		return nil
	}
	var errno windows.Errno
	if errors.As(e, &errno) && errno == errHotkeyAlreadyTaken {
		return fmt.Errorf("%s est déjà utilisé par une autre application ou par Windows : choisis-en un autre", s)
	}
	return fmt.Errorf("%s refusé par Windows : %v", s, e)
}

// set change le raccourci global ; attend la réponse du thread des raccourcis.
func (h *hotkeys) set(text string) error {
	req := hotkeyRequest{text: text, done: make(chan error, 1)}
	select {
	case h.reqs <- req:
	case <-time.After(2 * time.Second):
		return errors.New("raccourci global : le changement précédent n'est pas terminé")
	}
	procPostThreadMessageW.Call(uintptr(h.tid), wmAppHotkeyChange, 0, 0)
	select {
	case err := <-req.done:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("raccourci global : pas de réponse")
	}
}

// showWindow fait réapparaître la fenêtre (même réduite) et la met au premier
// plan. Appelé sur le thread du raccourci : Windows autorise le programme qui
// reçoit un raccourci global à passer au premier plan.
func (a *app) showWindow() {
	hwnd := uintptr(a.w.Window())
	if hwnd == 0 {
		return
	}
	if iconic, _, _ := procIsIconic.Call(hwnd); iconic != 0 {
		procShowWindow.Call(hwnd, swRestore)
	} else {
		procShowWindow.Call(hwnd, swShow) // aussi quand elle est cachée dans la zone de notification
	}
	if ok, _, _ := procSetForegroundWindow.Call(hwnd); ok == 0 {
		logWarn("app", "", "raccourci global : Windows n'a pas laissé la fenêtre passer au premier plan")
	}
	a.sendWindowState(currentWindowState(hwnd))
	a.eval("onWindowShown", nil)
}
