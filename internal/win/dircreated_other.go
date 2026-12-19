//go:build !windows

package win

import "os"

// DirCreated : hors Windows (tests), la date de modification du dossier.
func DirCreated(dir string) int64 {
	if dir == "" {
		return 0
	}
	st, err := os.Stat(dir)
	if err != nil {
		return 0
	}
	return st.ModTime().Unix()
}
