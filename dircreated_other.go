//go:build !windows

package main

import "os"

// dirCreated : hors Windows (tests), la date de modification du dossier.
func dirCreated(dir string) int64 {
	if dir == "" {
		return 0
	}
	st, err := os.Stat(dir)
	if err != nil {
		return 0
	}
	return st.ModTime().Unix()
}
