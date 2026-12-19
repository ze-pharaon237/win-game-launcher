package logging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLogFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	old := logger
	defer func() { logger = old }()
	Setup(dir, "/ignored", "warn")
	Info("test", "", "ne doit pas apparaître")
	Warn("test", "C:\\x", "visible %d", 42)
	logFile.setDir(t.TempDir()) // ferme le fichier

	name := logFileName(time.Now())
	if !strings.HasPrefix(name, "ngblays-game-launcher-") || len(name) != len("ngblays-game-launcher-2026-12-18T15.log") {
		t.Fatalf("nom : %s", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "visible 42") || strings.Contains(string(data), "ne doit pas") {
		t.Fatalf("contenu : %s", data)
	}
}
