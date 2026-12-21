package app

import "sync"

// Fenêtre réduite ou cachée : les messages de Go pour la page (a.eval) attendent son retour au
// lieu de la faire travailler pour rien (passe de jaquettes, fiches, scan). Un message remplace
// le précédent de même clé (msgKey) : la page reçoit au retour seulement le dernier état, dans
// l'ordre où il est arrivé.

// pageQueue : messages en attente. Utilisable depuis n'importe quelle goroutine.
type pageQueue struct {
	mu     sync.Mutex
	hidden bool
	msgs   []pageMsg
}

type pageMsg struct{ key, js string }

// hold garde le message js si la fenêtre est cachée et renvoie true ; false : il est à envoyer
// tout de suite.
func (q *pageQueue) hold(key, js string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.hidden {
		return false
	}
	for i, m := range q.msgs {
		if m.key == key {
			q.msgs = append(q.msgs[:i], q.msgs[i+1:]...)
			break
		}
	}
	q.msgs = append(q.msgs, pageMsg{key, js})
	return true
}

// setHidden note l'état de la fenêtre. Quand elle redevient visible, renvoie les messages en
// attente, à envoyer dans l'ordre.
func (q *pageQueue) setHidden(hidden bool) []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.hidden = hidden
	if hidden || len(q.msgs) == 0 {
		return nil
	}
	out := make([]string, len(q.msgs))
	for i, m := range q.msgs {
		out[i] = m.js
	}
	q.msgs = nil
	return out
}

// msgKey : clé d'un message pour la page. Les messages propres à un jeu (onCover, onDetails :
// argument avec un champ id) ne se remplacent que pour le même jeu.
func msgKey(fn string, arg any) string {
	var id string
	switch m := arg.(type) {
	case map[string]string:
		id = m["id"]
	case map[string]any:
		id, _ = m["id"].(string)
	}
	if id == "" {
		return fn
	}
	return fn + "\x00" + id
}
