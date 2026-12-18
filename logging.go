package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Journal : un fichier par heure, game-launcher-YYYY-MM-DDThh.log, dans le
// dossier choisi (par défaut celui de GameLauncher.exe). Le niveau se change
// sans redémarrer.

var logLevels = map[string]slog.Level{
	"debug": slog.LevelDebug,
	"info":  slog.LevelInfo,
	"warn":  slog.LevelWarn,
	"error": slog.LevelError,
}

var (
	logLevel = new(slog.LevelVar)
	logFile  = &hourlyFile{}
	logger   = slog.New(slog.DiscardHandler) // remplacé au démarrage, et dans les tests
)

// hourlyFile écrit dans le fichier de l'heure en cours, et passe au suivant
// quand l'heure change.
type hourlyFile struct {
	mu   sync.Mutex
	dir  string
	path string
	f    *os.File
}

func logFileName(t time.Time) string {
	return "game-launcher-" + t.Format("2006-01-02T15") + ".log"
}

func (h *hourlyFile) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	path := filepath.Join(h.dir, logFileName(time.Now()))
	if h.f == nil || path != h.path {
		if h.f != nil {
			h.f.Close()
			h.f = nil
		}
		if err := os.MkdirAll(h.dir, 0o755); err != nil {
			return 0, err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return 0, err
		}
		h.f, h.path = f, path
	}
	return h.f.Write(p)
}

func (h *hourlyFile) setDir(dir string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.f != nil {
		h.f.Close()
		h.f = nil
	}
	h.dir, h.path = dir, ""
}

// currentPath renvoie le fichier de l'heure en cours (il n'existe peut-être pas encore).
func (h *hourlyFile) currentPath() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return filepath.Join(h.dir, logFileName(time.Now()))
}

// setupLogging applique les réglages du journal. defaultDir est le dossier de l'exe.
func setupLogging(s LogSettings, defaultDir string) {
	dir := s.Dir
	if dir == "" {
		dir = defaultDir
	}
	logFile.setDir(dir)
	level, ok := logLevels[s.Level]
	if !ok {
		level = slog.LevelInfo
	}
	logLevel.Set(level)
	logger = slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: logLevel}))
}

func logAt(level slog.Level, source, path, format string, args ...any) {
	ctx := context.Background()
	if !logger.Enabled(ctx, level) {
		return
	}
	attrs := []any{"source", source}
	if path != "" {
		attrs = append(attrs, "path", path)
	}
	logger.Log(ctx, level, fmt.Sprintf(format, args...), attrs...)
}

func logDebug(source, path, format string, args ...any) {
	logAt(slog.LevelDebug, source, path, format, args...)
}
func logInfo(source, path, format string, args ...any) {
	logAt(slog.LevelInfo, source, path, format, args...)
}
func logWarn(source, path, format string, args ...any) {
	logAt(slog.LevelWarn, source, path, format, args...)
}
func logError(source, path, format string, args ...any) {
	logAt(slog.LevelError, source, path, format, args...)
}
