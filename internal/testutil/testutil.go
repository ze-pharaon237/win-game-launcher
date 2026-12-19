// Package testutil regroupe les aides communes aux tests des autres packages.
package testutil

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gamelauncher/internal/logging"
)

// MB : un mégaoctet, pour la taille des faux exécutables.
const MB = 1 << 20

// WriteFile crée un fichier (et ses dossiers) d'une taille donnée.
func WriteFile(t *testing.T, path string, content string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte(content)
	if size > len(data) {
		data = append(data, make([]byte, size-len(data))...)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// JSONString écrit s comme une chaîne JSON (chemins Windows compris).
func JSONString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}

// JPEG renvoie une petite image JPEG valide.
func JPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 6))
	img.Set(0, 0, color.White)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// CaptureLog envoie le journal dans un tampon pendant le test.
func CaptureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	t.Cleanup(logging.Redirect(&buf))
	return &buf
}
