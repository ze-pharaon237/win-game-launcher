// Package logging tient le journal de l'appli : un fichier par heure,
// ngblays-game-launcher-YYYY-MM-DDThh.log, dans le dossier choisi (par défaut le sous-dossier
// logs\ de l'appli). Le niveau se change sans redémarrer.
//
// L'exe n'a pas de console (-H windowsgui) : tout ce qui irait sur stderr serait perdu. Le
// journal reçoit donc aussi les messages du paquet log standard (ceux de go-webview2, dont
// ses log.Fatal) et, en cas de crash (panique non rattrapée, erreur fatale du runtime Go),
// le message et la pile de toutes les goroutines.
package logging

import (
	"context"
	"fmt"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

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
	return "ngblays-game-launcher-" + t.Format("2006-01-02T15") + ".log"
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
		// Un crash s'écrit à la fin du fichier de l'heure (le runtime garde sa propre copie
		// du descripteur : le fermer ici ne la ferme pas).
		debug.SetCrashOutput(f, debug.CrashOptions{})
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

// ValidLevel indique si level est un niveau connu : debug, info, warn ou error.
func ValidLevel(level string) bool {
	_, ok := logLevels[level]
	return ok
}

// CurrentPath renvoie le fichier du journal de l'heure en cours (il n'existe peut-être pas encore).
func CurrentPath() string { return logFile.currentPath() }

// Setup applique les réglages du journal : dossier (vide = defaultDir, le
// sous-dossier logs\ de l'appli) et niveau.
func Setup(dir, defaultDir, level string) {
	if dir == "" {
		dir = defaultDir
	}
	logFile.setDir(dir)
	lvl, ok := logLevels[level]
	if !ok {
		lvl = slog.LevelInfo
	}
	logLevel.Set(lvl)
	logger = slog.New(slog.NewTextHandler(logFile, &slog.HandlerOptions{Level: logLevel}))
	log.SetFlags(0)
	log.SetOutput(stdLog{})
}

// stdLog reçoit les messages du paquet log standard : niveau warn, source « go ».
type stdLog struct{}

func (stdLog) Write(p []byte) (int, error) {
	logAt(slog.LevelWarn, "go", "", "%s", strings.TrimRight(string(p), "\n"))
	return len(p), nil
}

// Panic note une panique rattrapée (recover) au niveau error, avec la pile de la goroutine.
func Panic(source string, r any) {
	logAt(slog.LevelError, source, "", "panique : %v\n%s", r, debug.Stack())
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

// Debug, Info, Warn et Error écrivent une ligne dans le journal. source : partie
// de l'appli (steam, epic, covers…) ; path : fichier ou dossier concerné, vide si aucun.
func Debug(source, path, format string, args ...any) {
	logAt(slog.LevelDebug, source, path, format, args...)
}
func Info(source, path, format string, args ...any) {
	logAt(slog.LevelInfo, source, path, format, args...)
}
func Warn(source, path, format string, args ...any) {
	logAt(slog.LevelWarn, source, path, format, args...)
}
func Error(source, path, format string, args ...any) {
	logAt(slog.LevelError, source, path, format, args...)
}

// Redirect envoie tout le journal (niveau debug compris) vers w, pour les
// tests. La fonction renvoyée remet le journal d'avant.
func Redirect(w io.Writer) (restore func()) {
	old := logger
	logger = slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return func() { logger = old }
}
