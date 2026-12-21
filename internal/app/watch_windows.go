package app

import (
	"path/filepath"
	"sync"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/library"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/win"
)

// Surveillance des dossiers et du registre (voir watch.go) : un changement relance un scan
// automatique (startAutoScan), regroupé avec les suivants par scanScheduler.

type watcher struct {
	mu      sync.Mutex
	watches map[string][]*win.Watch // par watchTarget.key()
	failed  map[string]bool         // surveillances impossibles déjà signalées dans le journal
	sched   scanScheduler
	timer   *time.Timer
	pending pendingDirs
	recheck *time.Timer // nouveau scan pour les dossiers en attente
}

// updateWatches met la surveillance en accord avec les réglages et le dernier scan. Appelé
// après chaque scan : les bibliothèques Steam ou le dossier Epic ont pu changer.
func (a *app) updateWatches(s config.Settings, env library.Env) {
	targets := watchTargets(s, env)
	w := &a.watcher
	var stop []*win.Watch
	// Fermées après le verrou : une surveillance qui signale un changement attend ce verrou.
	defer func() { closeAll(stop) }()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.watches == nil {
		w.watches, w.failed, w.pending = map[string][]*win.Watch{}, map[string]bool{}, pendingDirs{}
	}
	keep := map[string]bool{}
	for _, t := range targets {
		key := t.key()
		keep[key] = true
		if alive(w.watches[key]) {
			continue
		}
		stop = append(stop, w.watches[key]...)
		delete(w.watches, key)
		list, err := a.startWatch(t)
		if len(list) > 0 {
			w.watches[key] = list
			logging.Debug("watch", t.Dir, "surveillance %s en place", t.Kind)
		}
		switch {
		case err != nil && !w.failed[key]:
			w.failed[key] = true
			logging.Warn("watch", t.Dir, "surveillance %s impossible, nouveaux jeux à chercher à la main : %v", t.Kind, err)
		case err == nil:
			delete(w.failed, key)
		}
	}
	for key, list := range w.watches {
		if !keep[key] {
			stop = append(stop, list...)
			delete(w.watches, key)
		}
	}
}

func alive(list []*win.Watch) bool {
	if len(list) == 0 {
		return false
	}
	for _, w := range list {
		if !w.Alive() {
			return false
		}
	}
	return true
}

func closeAll(list []*win.Watch) {
	for _, w := range list {
		w.Close()
	}
}

func (a *app) startWatch(t watchTarget) ([]*win.Watch, error) {
	one := func(w *win.Watch, err error) ([]*win.Watch, error) {
		if err != nil {
			return nil, err
		}
		return []*win.Watch{w}, nil
	}
	switch t.Kind {
	case watchGameDir:
		return one(win.WatchDir(t.Dir, true, func(changes []win.DirChange) { a.gameDirChanged(t.Dir, changes) }))
	case watchFiles:
		return one(win.WatchDir(t.Dir, false, func(changes []win.DirChange) {
			for _, c := range changes {
				if c.Action == win.ChangeUnknown || t.Match(c.Name) {
					a.watchChanged(filepath.Join(t.Dir, c.Name))
					return
				}
			}
		}))
	case watchUbisoft:
		return win.WatchUbisoft(func() { a.watchChanged("registre d'Ubisoft Connect") })
	case watchBattleNet:
		return win.WatchBattleNet(func() { a.watchChanged("programmes installés (Battle.net)") })
	}
	return nil, nil
}

// gameDirChanged : dossier ajouté, retiré ou renommé dans un dossier de jeux. Un nouveau dossier
// reste en attente tant qu'il ne donne pas de jeu (copie en cours).
func (a *app) gameDirChanged(dir string, changes []win.DirChange) {
	now := time.Now()
	a.watcher.mu.Lock()
	for _, c := range changes {
		if c.Action == win.ChangeAdded || c.Action == win.ChangeNewName {
			a.watcher.pending.add(filepath.Join(dir, c.Name), now)
		}
	}
	a.watcher.mu.Unlock()
	name := dir
	if len(changes) > 0 && changes[0].Name != "" {
		name = filepath.Join(dir, changes[0].Name)
	}
	a.watchChanged(name)
}

// watchChanged : quelque chose a changé (what, pour le journal). Le scan part plus tard.
func (a *app) watchChanged(what string) {
	w := &a.watcher
	w.mu.Lock()
	defer w.mu.Unlock()
	first := w.sched.first.IsZero()
	due := w.sched.changed(time.Now())
	if first {
		logging.Info("watch", what, "changement : nouveau scan dans %s", time.Until(due).Round(time.Second))
	} else {
		logging.Debug("watch", what, "changement")
	}
	if w.timer != nil {
		w.timer.Stop()
	}
	w.timer = time.AfterFunc(time.Until(due), a.watchTimer)
}

func (a *app) watchTimer() {
	w := &a.watcher
	w.mu.Lock()
	now := time.Now()
	run := w.sched.take(now)
	if !run {
		if due := w.sched.due(); !due.IsZero() {
			w.timer = time.AfterFunc(due.Sub(now), a.watchTimer) // un changement est arrivé entre-temps
		}
	}
	w.mu.Unlock()
	if run {
		a.startAutoScan()
	}
}

// watchAfterScan : les dossiers en attente devenus des jeux sont oubliés ; pour les autres, un
// nouveau scan est prévu plus tard.
func (a *app) watchAfterScan(list []game.Game) {
	w := &a.watcher
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending == nil {
		return
	}
	if w.recheck != nil {
		w.recheck.Stop()
		w.recheck = nil
	}
	if d := w.pending.afterScan(list, time.Now(), files.IsDir); d > 0 {
		logging.Debug("watch", "", "%d nouveaux dossiers sans jeu pour l'instant : nouvel essai dans %s", len(w.pending), d)
		w.recheck = time.AfterFunc(d, func() { a.watchChanged("dossiers en attente d'un jeu") })
	}
}
