package game

import "testing"

func TestNameFromFolder(t *testing.T) {
	for in, want := range map[string]string{
		"WorldWarZ": "World War Z", "XDefiant": "XDefiant", "Hollow_Knight": "Hollow Knight",
		"FarCry6": "Far Cry 6", "rocketleague": "rocketleague", "ELDEN RING": "ELDEN RING", "Half-Life": "Half-Life",
	} {
		if got := NameFromFolder(in); got != want {
			t.Errorf("NameFromFolder(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestPlainText(t *testing.T) {
	got := PlainText("Un jeu &quot;culte&quot;<br>\r\n  de <b>FromSoftware</b> &amp; Bandai.")
	if got != `Un jeu "culte" de FromSoftware & Bandai.` {
		t.Fatalf("%q", got)
	}
}
