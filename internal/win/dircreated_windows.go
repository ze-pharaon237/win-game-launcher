package win

import (
	"os"
	"syscall"
	"time"
)

// DirCreated renvoie la date de création d'un dossier (secondes Unix), 0 si
// elle est inconnue : à peu près la date d'installation du jeu.
func DirCreated(dir string) int64 {
	if dir == "" {
		return 0
	}
	st, err := os.Stat(dir)
	if err != nil {
		return 0
	}
	if d, ok := st.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, d.CreationTime.Nanoseconds()).Unix()
	}
	return st.ModTime().Unix()
}
