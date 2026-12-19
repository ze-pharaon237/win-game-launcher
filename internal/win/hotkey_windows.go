package win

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
)

const (
	wmHotkey              = 0x0312
	wmAppHotkeyChange     = 0x8000 + 1 // WM_APP + 1 : changer de raccourci
	hotkeyID              = 1
	modNoRepeat           = 0x4000
	errHotkeyAlreadyTaken = 1409 // ERROR_HOTKEY_ALREADY_REGISTERED
)

// Hotkey : un raccourci clavier global. La valeur zéro veut dire « aucun ».
type Hotkey struct {
	Mods uint32 // modificateurs de RegisterHotKey (MOD_CONTROL, MOD_ALT…)
	Key  uint32 // code de touche virtuelle
	Name string // « Ctrl+Alt+G », pour les messages d'erreur
}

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
	key  Hotkey
	done chan error
}

// Hotkeys : le thread des raccourcis globaux.
type Hotkeys struct {
	tid  uint32
	reqs chan hotkeyRequest
}

// StartHotkeys démarre le thread des raccourcis globaux. pressed est appelé (sur
// ce thread) à chaque appui : Windows autorise le programme qui reçoit un
// raccourci global à passer au premier plan.
func StartHotkeys(pressed func()) *Hotkeys {
	h := &Hotkeys{reqs: make(chan hotkeyRequest, 1)}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread() // RegisterHotKey et WM_HOTKEY sont liés à ce thread
		h.tid = windows.GetCurrentThreadId()
		var m winMsg
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // crée la file de messages du thread
		close(ready)
		var current Hotkey
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			switch m.Message {
			case wmHotkey:
				if m.WParam == hotkeyID {
					pressed()
				}
			case wmAppHotkeyChange:
				for {
					select {
					case req := <-h.reqs:
						err := registerHotkey(current, req.key)
						if err == nil {
							current = req.key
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

// registerHotkey remplace l'ancien raccourci par le nouveau (zéro : aucun). Si
// le nouveau est refusé, l'ancien est remis.
func registerHotkey(old, key Hotkey) error {
	if old == key {
		return nil
	}
	procUnregisterHotKey.Call(0, hotkeyID)
	if key == (Hotkey{}) {
		return nil
	}
	err := registerOne(key)
	if err != nil && old != (Hotkey{}) {
		_ = registerOne(old)
	}
	return err
}

func registerOne(k Hotkey) error {
	r, _, e := procRegisterHotKey.Call(0, hotkeyID, uintptr(k.Mods|modNoRepeat), uintptr(k.Key))
	if r != 0 {
		return nil
	}
	var errno windows.Errno
	if errors.As(e, &errno) && errno == errHotkeyAlreadyTaken {
		return fmt.Errorf("%s est déjà utilisé par une autre application ou par Windows : choisis-en un autre", k.Name)
	}
	return fmt.Errorf("%s refusé par Windows : %v", k.Name, e)
}

// Set change le raccourci global ; attend la réponse du thread des raccourcis.
func (h *Hotkeys) Set(key Hotkey) error {
	req := hotkeyRequest{key: key, done: make(chan error, 1)}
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
