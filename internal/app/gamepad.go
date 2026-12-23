package app

import "time"

// Bouton Xbox de la manette : afficher ou réduire la fenêtre (Paramètres > Raccourcis). La
// lecture de la manette (Windows) est dans gamepad_windows.go ; ici, seulement quand un appui
// compte.

// padPoll : intervalle entre deux lectures de la manette.
const padPoll = 50 * time.Millisecond

// padTrigger décide quand le bouton déclenche l'action : à l'appui (hold == 0), ou une fois
// gardé enfoncé hold. Une seule fois par appui : il faut relâcher le bouton pour recommencer.
type padTrigger struct {
	hold  time.Duration
	down  bool      // bouton enfoncé à la lecture précédente
	since time.Time // début de l'appui en cours
	fired bool      // action déjà faite pour cet appui
}

// newPadTrigger : un bouton déjà enfoncé au démarrage de la lecture ne compte qu'une fois
// relâché.
func newPadTrigger(hold time.Duration) *padTrigger {
	return &padTrigger{hold: hold, down: true, fired: true}
}

// update reçoit chaque lecture du bouton ; true quand l'action est à faire.
func (t *padTrigger) update(pressed bool, now time.Time) bool {
	if !pressed {
		t.down, t.fired = false, false
		return false
	}
	if !t.down {
		t.down, t.since = true, now
	}
	if t.fired || now.Sub(t.since) < t.hold {
		return false
	}
	t.fired = true
	return true
}
