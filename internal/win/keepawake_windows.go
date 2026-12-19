package win

import (
	"runtime"

	"gamelauncher/internal/logging"
)

// Pas de mise en veille (et écran allumé) en mode console.

var procSetThreadExecState = kernel32.NewProc("SetThreadExecutionState")

const (
	esContinuous      = 0x80000000
	esSystemRequired  = 0x1
	esDisplayRequired = 0x2
)

// KeepAwake garde le PC (et l'écran) éveillés. SetThreadExecutionState vaut pour le thread
// qui l'appelle, tant qu'il vit : un thread lui est réservé.
type KeepAwake struct{ ch chan uint32 }

func StartKeepAwake() *KeepAwake {
	k := &KeepAwake{ch: make(chan uint32, 8)}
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
				logging.Info("app", "", "mise en veille de nouveau permise")
			case flags&esDisplayRequired != 0:
				logging.Info("app", "", "mode console : pas de mise en veille, écran allumé")
			default:
				logging.Info("app", "", "mode console : pas de mise en veille")
			}
		}
	}()
	return k
}

// Set : system empêche la mise en veille ; display garde aussi l'écran allumé
// (seulement avec system). Les deux à false : mise en veille de nouveau permise.
func (k *KeepAwake) Set(system, display bool) {
	flags := uint32(0)
	if system {
		flags = esSystemRequired
		if display {
			flags |= esDisplayRequired
		}
	}
	k.ch <- flags
}
