package win

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Une seule instance de l'appli par session Windows, quel que soit le dossier de l'exe : avec
// la fenêtre cachée, relancer ngblays-game-launcher.exe la fait réapparaître au lieu d'en
// ouvrir une deuxième.

var procRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")

const hwndBroadcast = 0xFFFF

// Messages enregistrés : « TaskbarCreated » quand l'Explorateur redémarre (l'icône est
// alors à remettre), et celui d'une deuxième instance qui demande d'afficher la fenêtre.
var (
	msgTaskbarCreated = registerMessage("TaskbarCreated")
	msgShowInstance   = registerMessage("ngblays-game-launcher.ShowWindow")
)

// instanceMutex : nommé dans l'espace Local\ de la session, donc un par utilisateur connecté.
const instanceMutex = `Local\ngblays-game-launcher`

func registerMessage(name string) uintptr {
	m, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(name))))
	return m
}

// OtherInstance indique si l'appli tourne déjà dans cette session, depuis n'importe quel
// dossier. Si oui, et si on n'est pas lancé au démarrage de Windows, sa fenêtre est priée de
// réapparaître (FrameEvents.ShowRequested).
func OtherInstance(autostart bool) bool {
	_, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(instanceMutex))
	// Accès refusé : le mutex existe, créé par une instance lancée en administrateur.
	if err != windows.ERROR_ALREADY_EXISTS && err != windows.ERROR_ACCESS_DENIED {
		return false // le mutex reste ouvert jusqu'à la fin du programme
	}
	if !autostart {
		AllowForeground() // l'autre instance a le droit de passer au premier plan
		procPostMessageW.Call(hwndBroadcast, msgShowInstance, 0, 0)
	}
	return true
}
