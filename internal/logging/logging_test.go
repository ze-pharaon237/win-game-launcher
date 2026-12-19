package logging

import (
	"bytes"
	"log"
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

// Les messages du paquet log standard (go-webview2) et les paniques rattrapées vont au journal.
func TestStdLogAndPanic(t *testing.T) {
	old := logger
	defer func() { logger = old; log.SetOutput(os.Stderr); log.SetFlags(log.LstdFlags) }()
	Setup(t.TempDir(), "/ignored", "info")
	var buf bytes.Buffer
	defer Redirect(&buf)()

	log.Printf("invalid RPC message: %v", "x")
	func() {
		defer func() { Panic("ui", recover()) }()
		panic("boum")
	}()

	out := buf.String()
	for _, want := range []string{"level=WARN", "source=go", "invalid RPC message: x",
		"level=ERROR", "panique : boum", "TestStdLogAndPanic"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q absent du journal :\n%s", want, out)
		}
	}
}
