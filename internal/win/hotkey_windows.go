package win

import (
	"errors"
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Raccourcis globaux (« afficher la fenêtre », « réduire la fenêtre ») : RegisterHotKey, sur un
// thread à part qui ne fait que les attendre. Windows envoie WM_HOTKEY à ce thread même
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
	keys  map[int]Hotkey // nouveaux raccourcis, par numéro (pause == nil)
	pause *bool          // mettre en pause ou reprendre (keys == nil)
	done  chan error
}

// Hotkeys : le thread des raccourcis globaux.
type Hotkeys struct {
	tid  uint32
	reqs chan hotkeyRequest
}

// StartHotkeys démarre le thread des raccourcis globaux. pressed est appelé (sur
// ce thread) à chaque appui, avec le numéro du raccourci (voir Set) : Windows
// autorise le programme qui reçoit un raccourci global à passer au premier plan.
func StartHotkeys(pressed func(id int)) *Hotkeys {
	h := &Hotkeys{reqs: make(chan hotkeyRequest, 1)}
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread() // RegisterHotKey et WM_HOTKEY sont liés à ce thread
		h.tid = windows.GetCurrentThreadId()
		var m winMsg
		procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0) // crée la file de messages du thread
		close(ready)
		current := map[int]Hotkey{}
		paused := false
		for {
			r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			switch m.Message {
			case wmHotkey:
				if _, ok := current[int(m.WParam)]; ok && !paused {
					pressed(int(m.WParam))
				}
			case wmAppHotkeyChange:
				for {
					select {
					case req := <-h.reqs:
						var err error
						switch {
						case req.pause != nil && *req.pause != paused:
							paused = *req.pause
							if paused {
								unregisterHotkeys(current)
							} else {
								err = registerHotkeys(current)
							}
						case req.keys != nil && paused:
							current = req.keys // enregistrés à la reprise
						case req.keys != nil:
							unregisterHotkeys(current)
							if err = registerHotkeys(req.keys); err != nil {
								_ = registerHotkeys(current) // les anciens sont remis
							} else {
								current = req.keys
							}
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

// registerHotkeys enregistre les raccourcis (valeur zéro : ignorée). Si l'un est refusé, ceux
// déjà enregistrés sont retirés.
func registerHotkeys(keys map[int]Hotkey) error {
	done := map[int]Hotkey{}
	for id, k := range keys {
		if k == (Hotkey{}) {
			continue
		}
		if err := registerOne(id, k); err != nil {
			unregisterHotkeys(done)
			return err
		}
		done[id] = k
	}
	return nil
}

func unregisterHotkeys(keys map[int]Hotkey) {
	for id := range keys {
		procUnregisterHotKey.Call(0, uintptr(id))
	}
}

func registerOne(id int, k Hotkey) error {
	r, _, e := procRegisterHotKey.Call(0, uintptr(id), uintptr(k.Mods|modNoRepeat), uintptr(k.Key))
	if r != 0 {
		return nil
	}
	var errno windows.Errno
	if errors.As(e, &errno) && errno == errHotkeyAlreadyTaken {
		return fmt.Errorf("%s est déjà utilisé par une autre application ou par Windows : choisis-en un autre", k.Name)
	}
	return fmt.Errorf("%s refusé par Windows : %v", k.Name, e)
}

// Set remplace tous les raccourcis globaux : keys donne chacun par son numéro (1 et plus),
// valeur zéro pour aucun. Si l'un est refusé, les anciens restent. Attend la réponse du thread.
func (h *Hotkeys) Set(keys map[int]Hotkey) error {
	return h.send(hotkeyRequest{keys: keys})
}

// Pause retire les raccourcis globaux (true) le temps d'en saisir un dans l'interface, puis les
// remet (false). Sans cela, Windows garderait pour lui l'appui sur un raccourci déjà pris.
func (h *Hotkeys) Pause(on bool) error {
	return h.send(hotkeyRequest{pause: &on})
}

func (h *Hotkeys) send(req hotkeyRequest) error {
	req.done = make(chan error, 1)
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

// Touche interne du bouton Xbox de la manette. Windows ne laisse une appli passer au premier plan
// (ou le rendre proprement à la fenêtre suivante en se réduisant) que si elle vient de recevoir
// une touche ou un raccourci global, et un appui sur la manette n'en est pas un. L'appli enregistre
// donc un raccourci global sur une touche qui n'existe sur aucun clavier (PadKey), sans
// modificateur, et le bouton simule l'appui sur cette touche : Windows l'avale (la fenêtre de
// devant ne reçoit rien) et envoie WM_HOTKEY au thread des raccourcis, qui a alors le droit de
// passer au premier plan, comme au clavier. Le relâchement est envoyé une fois l'appli au premier
// plan : c'est elle qui le reçoit.

// PadKey : code de touche sans usage, absent de tous les claviers.
const PadKey = 0xE8

var (
	procSendInput        = user32.NewProc("SendInput")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
)

const (
	inputKeyboard = 1
	keyEventKeyUp = 0x0002
)

// keyInput reprend INPUT (type INPUT_KEYBOARD) en 64 bits : 40 octets, la taille de l'union
// avec MOUSEINPUT.
type keyInput struct {
	Type  uint32
	_     uint32
	Vk    uint16
	Scan  uint16
	Flags uint32
	Time  uint32
	_     uint32
	Extra uintptr
	_     [8]byte
}

// SendKey simule l'appui (up == false) ou le relâchement d'une touche (SendInput).
func SendKey(vk uint16, up bool) error {
	k := keyInput{Type: inputKeyboard, Vk: vk}
	if up {
		k.Flags = keyEventKeyUp
	}
	n, _, e := procSendInput.Call(1, uintptr(unsafe.Pointer(&k)), unsafe.Sizeof(k))
	if n != 1 {
		// Bloqué par Windows quand la fenêtre de devant est celle d'un programme lancé en administrateur.
		return fmt.Errorf("touche simulée refusée par Windows : %v", e)
	}
	return nil
}

// KeyDown indique si Windows voit la touche enfoncée. Une touche simulée n'y apparaît qu'une
// fois traitée par Windows, un peu après SendKey.
func KeyDown(vk uint16) bool {
	r, _, _ := procGetAsyncKeyState.Call(uintptr(vk))
	return r&0x8000 != 0
}
