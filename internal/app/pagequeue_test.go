package app

import (
	"reflect"
	"testing"
)

func TestPageQueue(t *testing.T) {
	var q pageQueue
	if q.hold("onScanDone", "scan1") {
		t.Fatal("fenêtre visible : le message doit partir tout de suite")
	}

	q.setHidden(true)
	for _, m := range []struct{ key, js string }{
		{"onScanDone", "scan1"},
		{"onCover\x00a", "coverA1"},
		{"onCover\x00b", "coverB"},
		{"onCoverPending", "pending1"},
		{"onCover\x00a", "coverA2"},
		{"onScanDone", "scan2"},
		{"onCoverPending", "pending2"},
	} {
		if !q.hold(m.key, m.js) {
			t.Fatalf("fenêtre cachée : %s doit attendre", m.js)
		}
	}
	if got := q.setHidden(true); got != nil {
		t.Fatalf("toujours cachée : rien à envoyer, reçu %v", got)
	}

	got := q.setHidden(false)
	want := []string{"coverB", "coverA2", "scan2", "pending2"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("au retour : %v, attendu %v", got, want)
	}
	if got := q.setHidden(false); got != nil {
		t.Fatalf("déjà envoyés : %v", got)
	}
	if q.hold("onScanDone", "scan3") {
		t.Fatal("de nouveau visible : le message doit partir tout de suite")
	}
}

func TestMsgKey(t *testing.T) {
	for _, c := range []struct {
		fn   string
		arg  any
		want string
	}{
		{"onScanDone", []string{"x"}, "onScanDone"},
		{"onWindowShown", nil, "onWindowShown"},
		{"onCover", map[string]string{"id": "steam:1", "cover": "u"}, "onCover\x00steam:1"},
		{"onDetails", map[string]any{"id": "epic:2", "details": 1}, "onDetails\x00epic:2"},
		{"onCoverPending", map[string]any{"ids": []string{"a"}, "until": 0}, "onCoverPending"},
	} {
		if got := msgKey(c.fn, c.arg); got != c.want {
			t.Errorf("msgKey(%s) = %q, attendu %q", c.fn, got, c.want)
		}
	}
}
