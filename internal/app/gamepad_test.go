package app

import (
	"slices"
	"testing"
	"time"
)

// padRun envoie une lecture toutes les padPoll (true : bouton enfoncé) et renvoie les numéros
// des lectures qui déclenchent l'action.
func padRun(t *padTrigger, reads string) []int {
	var fired []int
	now := time.Unix(1_000_000, 0)
	for i, r := range reads {
		if t.update(r == '1', now) {
			fired = append(fired, i)
		}
		now = now.Add(padPoll)
	}
	return fired
}

func TestPadTrigger(t *testing.T) {
	for _, c := range []struct {
		name  string
		hold  time.Duration
		reads string
		want  []int
	}{
		{"appui", 0, "0011100110", []int{2, 7}},
		{"appui gardé : une seule fois", 0, "01111111111", []int{1}},
		{"déjà enfoncé au démarrage", 0, "1110010", []int{5}},
		{"maintien atteint", 200 * time.Millisecond, "0111110", []int{5}},
		{"maintien trop court", 200 * time.Millisecond, "01110111", nil},
		{"maintien gardé : une seule fois", 200 * time.Millisecond, "011111111111", []int{5}},
		{"manette débranchée pendant le maintien", 200 * time.Millisecond, "01101110", nil},
	} {
		got := padRun(newPadTrigger(c.hold), c.reads)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s : %v, attendu %v", c.name, got, c.want)
		}
	}
}
