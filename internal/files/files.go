// Package files regroupe les petits outils sur les fichiers et les chemins,
// partagés par tous les packages.
package files

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func IsDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func IsFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// PathKey sert à comparer des chemins : Windows ignore la casse.
func PathKey(p string) string {
	return strings.ToLower(filepath.Clean(p))
}

// AnyBase renvoie le dernier élément d'un chemin, avec « \ » ou « / ».
func AnyBase(p string) string {
	p = strings.TrimRight(p, `\/`)
	if i := strings.LastIndexAny(p, `\/`); i >= 0 {
		return p[i+1:]
	}
	return p
}

// List remplace filepath.Glob, qui prend les « [ ] » des noms de dossiers
// pour des motifs : fichiers de dir dont le nom (en minuscules) commence par
// prefix et finit par suffix.
func List(dir, prefix, suffix string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		n := strings.ToLower(e.Name())
		if !e.IsDir() && strings.HasPrefix(n, prefix) && strings.HasSuffix(n, suffix) {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// TrimBOM retire l'en-tête UTF-8 que certains outils Windows ajoutent aux
// fichiers JSON, et que encoding/json refuse.
func TrimBOM(data []byte) []byte {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return data[3:]
	}
	return data
}

// DirSize additionne la taille des fichiers d'un dossier.
func DirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // dossier illisible : on continue avec le reste
		}
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
