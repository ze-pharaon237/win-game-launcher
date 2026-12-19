package win

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Ouvrir un fichier, un dossier, une adresse ou un programme, et afficher une erreur.

// ShellOpen ouvre un fichier, un dossier ou une adresse (steam://…) comme un
// double-clic. dir : dossier courant du programme lancé, vide si sans importance.
func ShellOpen(target, dir string) error { return ShellRun(target, "", dir) }

// ShellRun ouvre un fichier, une adresse ou un programme (avec ses arguments).
func ShellRun(target, args, dir string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	var params *uint16
	if args != "" {
		if params, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	var cwd *uint16
	if dir != "" {
		if cwd, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, verb, file, params, cwd, windows.SW_SHOWNORMAL)
}

// ExplorerPath : C:\Windows\explorer.exe, plutôt qu'un explorer.exe cherché dans le PATH.
func ExplorerPath() string {
	if dir, err := windows.GetWindowsDirectory(); err == nil && dir != "" {
		return filepath.Join(dir, "explorer.exe")
	}
	return "explorer.exe"
}

// ErrorBox affiche un message d'erreur dans une boîte de dialogue, et attend qu'on la ferme.
func ErrorBox(title, msg string) {
	text, _ := windows.UTF16PtrFromString(msg)
	t, _ := windows.UTF16PtrFromString(title)
	windows.MessageBox(0, text, t, windows.MB_OK|windows.MB_ICONERROR)
}
