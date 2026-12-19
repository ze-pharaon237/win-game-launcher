package win

import (
	"fmt"
	"hash/fnv"
	"strings"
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
// de l'espace Local\). Si oui, et si on n'est pas lancé au démarrage de Windows, sa fenêtre
// est priée de réapparaître (FrameEvents.ShowRequested).
func OtherInstance(exeDir string, autostart bool) bool {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(exeDir)))
	instanceKey = h.Sum32()
	name := fmt.Sprintf(`Local\ngblays-game-launcher-%08x`, instanceKey)
	_, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(name))
	// Accès refusé : le mutex existe, créé par une instance lancée en administrateur.
	if err != windows.ERROR_ALREADY_EXISTS && err != windows.ERROR_ACCESS_DENIED {
		return false // le mutex reste ouvert jusqu'à la fin du programme
	}
	if !autostart {
		AllowForeground() // l'autre instance a le droit de passer au premier plan
		procPostMessageW.Call(hwndBroadcast, msgShowInstance, uintptr(instanceKey), 0)
	}
	return true
}
