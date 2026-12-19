package win

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"gamelauncher/internal/logging"
)

// Démarrage avec Windows : une valeur dans la clé Run de l'utilisateur.

const (
	runKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValue = "ngblays-game-launcher"
	// legacyRunValue : nom de la valeur dans les premières versions (GameLauncher.exe).
	legacyRunValue = "GameLauncher"
	// autostartArg : ajouté à la commande du registre, pour savoir qu'on démarre avec Windows.
	autostartArg = "--autostart"
)

// SetAutostart ajoute ou retire ngblays-game-launcher.exe des programmes lancés à l'ouverture de
// session (registre de l'utilisateur, sans droits d'administrateur).
func SetAutostart(on bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("démarrage avec Windows : registre inaccessible : %v", err)
	}
	defer k.Close()
	removeLegacyAutostart(k, exe)
	if on {
		cmd := `"` + exe + `" ` + autostartArg
		if cur, _, err := k.GetStringValue(runValue); err == nil && cur == cmd {
			return nil
		}
		if err := k.SetStringValue(runValue, cmd); err != nil {
			return fmt.Errorf("démarrage avec Windows : %v", err)
		}
		logging.Info("app", cmd, "démarrage avec Windows activé")
		return nil
	}
	if err := k.DeleteValue(runValue); err == nil {
		logging.Info("app", "", "démarrage avec Windows désactivé")
	} else if err != registry.ErrNotExist {
		return fmt.Errorf("démarrage avec Windows : %v", err)
	}
	return nil
}

// removeLegacyAutostart retire la valeur des premières versions si elle lance un exe de ce
// dossier : la nouvelle valeur (runValue) la remplace quand l'option est activée.
func removeLegacyAutostart(k registry.Key, exe string) {
	cur, _, err := k.GetStringValue(legacyRunValue)
	if err != nil || !strings.HasPrefix(cur, `"`) {
		return
	}
	old, _, _ := strings.Cut(cur[1:], `"`)
	if !strings.EqualFold(filepath.Dir(old), filepath.Dir(exe)) {
		return // autre copie de l'appli, ailleurs : pas touchée
	}
	if err := k.DeleteValue(legacyRunValue); err == nil {
		logging.Info("app", cur, "démarrage avec Windows : ancienne valeur retirée")
	}
}

// StartedWithWindows : lancé par le registre à l'ouverture de session.
func StartedWithWindows() bool {
	for _, arg := range os.Args[1:] {
		if strings.EqualFold(arg, autostartArg) {
			return true
		}
	}
	return false
}
