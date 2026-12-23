package app

import (
	"sync"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/win"
)

// padWatch : lecture du bouton Xbox, seulement quand l'option est activée (aucune goroutine
// sinon).
type padWatch struct {
	mu   sync.Mutex
	stop chan struct{} // nil : pas de lecture en cours
	cur  config.GamepadSettings
}

// applyGamepad démarre, arrête ou relance la lecture du bouton Xbox selon les réglages : au
// démarrage et à l'enregistrement des paramètres.
func (a *app) applyGamepad() {
	a.mu.Lock()
	s := a.settings.Gamepad
	a.mu.Unlock()
	p := &a.pad
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stop != nil && s == p.cur {
		return
	}
	if p.stop != nil {
		close(p.stop)
		p.stop = nil
		logging.Info("gamepad", "", "bouton Xbox : lecture arrêtée")
	}
	p.cur = s
	if !s.Toggle {
		return
	}
	x, err := win.OpenXInput()
	if err != nil {
		logging.Warn("gamepad", "", "bouton Xbox impossible à lire : %v", err)
		return
	}
	p.stop = make(chan struct{})
	go a.padLoop(x, newPadTrigger(s.Hold()), p.stop)
	if h := s.Hold(); h > 0 {
		logging.Info("gamepad", "", "bouton Xbox : afficher ou réduire la fenêtre, maintien de %v", h)
	} else {
		logging.Info("gamepad", "", "bouton Xbox : afficher ou réduire la fenêtre, à l'appui")
	}
}

// padLoop lit la manette toutes les padPoll jusqu'à stop.
func (a *app) padLoop(x *win.XInput, t *padTrigger, stop chan struct{}) {
	tick := time.NewTicker(padPoll)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-tick.C:
			if t.update(x.Guide(now), now) {
				a.padPressed()
			}
		}
	}
}

// padPressed : appui sur le bouton Xbox, depuis la goroutine qui lit la manette. Le bouton
// simule l'appui sur la touche interne (win.PadKey) : Windows l'avale comme raccourci global et
// la suite se passe sur le thread des raccourcis (padHotkey), avec le droit de passer au premier
// plan, comme au clavier.
func (a *app) padPressed() {
	a.stateMu.Lock()
	paused := a.hotkeysPaused
	a.stateMu.Unlock()
	if paused {
		return // saisie d'un raccourci dans les paramètres : raccourcis globaux retirés
	}
	if err := win.SendKey(win.PadKey, false); err != nil {
		logging.Warn("gamepad", "", "bouton Xbox : %v", err)
		return
	}
	logging.Debug("gamepad", "", "bouton Xbox : touche interne envoyée")
	// Si le raccourci interne n'arrive pas (refusé à l'enregistrement), la touche ne doit pas
	// rester enfoncée pour Windows.
	time.AfterFunc(time.Second, func() {
		if win.KeyDown(win.PadKey) {
			logging.Warn("gamepad", "", "bouton Xbox : raccourci interne pas reçu, touche relâchée")
			_ = win.SendKey(win.PadKey, true)
		}
	})
}

// padHotkey : la touche interne est arrivée, sur le thread des raccourcis. Comme le raccourci
// « afficher / réduire » quand c'est le même : fenêtre au premier plan, elle se réduit ; sinon
// (cachée, réduite ou un jeu devant) elle revient. Le relâchement de la touche part pendant que
// l'appli est au premier plan, pour que ce soit elle qui le reçoive, pas la fenêtre de devant.
func (a *app) padHotkey() {
	hwnd := a.hwnd()
	if win.State(hwnd) != win.StateMinimized && win.IsForeground(hwnd) {
		a.releasePadKey()
		logging.Debug("gamepad", "", "bouton Xbox : fenêtre réduite")
		a.w.Dispatch(a.minimizeWindow)
		return
	}
	a.showWindow()
	a.releasePadKey()
	logging.Debug("gamepad", "", "bouton Xbox : fenêtre affichée")
}

// releasePadKey relâche la touche interne et attend que Windows l'ait traité (100 ms au plus) :
// la fenêtre au premier plan à ce moment-là est celle qui le reçoit.
func (a *app) releasePadKey() {
	if err := win.SendKey(win.PadKey, true); err != nil {
		logging.Warn("gamepad", "", "bouton Xbox : %v", err)
		return
	}
	for i := 0; i < 20 && win.KeyDown(win.PadKey); i++ {
		time.Sleep(5 * time.Millisecond)
	}
}
