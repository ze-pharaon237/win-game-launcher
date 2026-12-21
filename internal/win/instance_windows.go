package win

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Une seule instance de l'appli par dossier : avec la fenêtre cachée, relancer
// ngblays-game-launcher.exe la fait réapparaître au lieu d'en ouvrir une deuxième. Des copies
// dans des dossiers différents (essais en développement) tournent chacune de leur côté.

var procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")

const hwndBroadcast = 0xFFFF

// Messages enregistrés : « TaskbarCreated » quand l'Explorateur redémarre (l'icône est
// alors à remettre), et celui d'une deuxième instance qui demande d'afficher la fenêtre.
var (
	msgTaskbarCreated = registerMessage("TaskbarCreated")
	msgShowInstance   = registerMessage("ngblays-game-launcher.ShowWindow")
	instanceKey       uint32 // dossier de l'appli (haché) : seule l'instance de ce dossier répond
)

func registerMessage(name string) uintptr {
	m, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
	return m
}

// OtherInstance indique si l'appli tourne déjà depuis ce dossier, dans cette session (mutex
// de l'espace Local\). Si oui, et si on n'est pas lancé au démarrage de Windows (quiet), sa
// fenêtre est priée de réapparaître (FrameEvents.ShowRequested). wait : temps laissé à l'autre
// instance pour se fermer (relance après une mise à jour), 0 pour ne pas attendre.
func OtherInstance(exeDir string, quiet bool, wait time.Duration) bool {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(exeDir)))
	instanceKey = h.Sum32()
	name := windows.StringToUTF16Ptr(fmt.Sprintf(`Local\ngblays-game-launcher-%08x`, instanceKey))
	deadline := time.Now().Add(wait)
	for {
		m, err := windows.CreateMutex(nil, false, name)
		// Accès refusé : le mutex existe, créé par une instance lancée en administrateur.
		if err != windows.ERROR_ALREADY_EXISTS && err != windows.ERROR_ACCESS_DENIED {
			return false // le mutex reste ouvert jusqu'à la fin du programme
		}
		if time.Now().After(deadline) {
			break
		}
		if m != 0 {
			windows.CloseHandle(m)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !quiet {
		AllowForeground() // l'autre instance a le droit de passer au premier plan
		procPostMessageW.Call(hwndBroadcast, msgShowInstance, uintptr(instanceKey), 0)
	}
	return true
}
