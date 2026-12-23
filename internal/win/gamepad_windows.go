package win

import (
	"fmt"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Bouton Xbox des manettes (le bouton rond lumineux), lu par XInput même quand la fenêtre est
// cachée ou qu'un jeu est au premier plan.
//
// XInputGetState, la fonction documentée, ne donne pas ce bouton : on passe par
// XInputGetStateEx, même structure avec le bouton en plus (0x0400), exportée par xinput1_4.dll
// (fournie avec Windows) sous le seul numéro 100, sans nom. Non documentée, mais utilisée depuis
// longtemps par Steam, DS4Windows et d'autres.
//
// Seules les manettes XInput (Xbox et compatibles) sont vues. Une manette PlayStation ne l'est
// que si un outil la fait passer pour une manette Xbox (DS4Windows…).

const (
	xinputSlots           = 4      // XInput gère 4 manettes au plus
	xinputGuide           = 0x0400 // bouton Xbox dans wButtons (XInputGetStateEx seulement)
	xinputStateExOrdinal  = 100
	errDeviceNotConnected = 1167 // ERROR_DEVICE_NOT_CONNECTED
	// Lire un emplacement vide est lent (XInput cherche la manette) : on ne le refait que de
	// temps en temps. Une manette branchée est donc vue au plus tard après ce délai.
	xinputEmptyRetry = 2 * time.Second
)

// xinputState reprend XINPUT_STATE, avec de la place en plus : selon les versions,
// XInputGetStateEx écrit un champ de plus à la fin.
type xinputState struct {
	Packet                             uint32
	Buttons                            uint16
	LeftTrigger, RightTrigger          uint8
	ThumbLX, ThumbLY, ThumbRX, ThumbRY int16
	_                                  [4]byte
}

var xinput struct {
	once sync.Once
	proc uintptr
	err  error
}

// XInput lit le bouton Xbox des manettes branchées. Une seule goroutine à la fois.
type XInput struct {
	proc uintptr
	next [xinputSlots]time.Time // prochaine lecture d'un emplacement trouvé vide
}

// OpenXInput charge xinput1_4.dll (depuis System32 seulement) et y trouve XInputGetStateEx.
func OpenXInput() (*XInput, error) {
	xinput.once.Do(func() {
		h, err := windows.LoadLibraryEx("xinput1_4.dll", 0, windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
		if err != nil {
			xinput.err = fmt.Errorf("xinput1_4.dll introuvable : %v", err)
			return
		}
		p, err := windows.GetProcAddressByOrdinal(h, xinputStateExOrdinal)
		if err != nil {
			xinput.err = fmt.Errorf("XInputGetStateEx introuvable dans xinput1_4.dll : %v", err)
			return
		}
		xinput.proc = p
	})
	if xinput.err != nil {
		return nil, xinput.err
	}
	return &XInput{proc: xinput.proc}, nil
}

// Guide indique si le bouton Xbox d'une des manettes est enfoncé.
func (x *XInput) Guide(now time.Time) bool {
	pressed := false
	for i := range x.next {
		if now.Before(x.next[i]) {
			continue
		}
		var st xinputState
		r, _, _ := syscall.SyscallN(x.proc, uintptr(i), uintptr(unsafe.Pointer(&st)))
		switch r {
		case 0:
			pressed = pressed || st.Buttons&xinputGuide != 0
		case errDeviceNotConnected:
			x.next[i] = now.Add(xinputEmptyRetry)
		}
	}
	return pressed
}
