package app

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"gamelauncher/internal/logging"
)

func TestLogBinding(t *testing.T) {
	var buf bytes.Buffer
	defer logging.Redirect(&buf)()

	ok, _ := logBinding("goOk", func(a, b int) (int, error) { return a + b, nil })
	if n, err := ok.(func(int, int) (int, error))(2, 3); n != 5 || err != nil {
		t.Fatalf("goOk : %d, %v", n, err)
	}

	failing, _ := logBinding("goFail", func() error { return errors.New("dossier introuvable") })
	if err := failing.(func() error)(); err == nil || err.Error() != "dossier introuvable" {
		t.Fatalf("goFail : %v", err)
	}

	panicking, _ := logBinding("goPanic", func(s []string) (string, error) { return s[3], nil })
	s, err := panicking.(func([]string) (string, error))(nil)
	if s != "" || err == nil || !strings.Contains(err.Error(), "goPanic") {
		t.Fatalf("goPanic : %q, %v", s, err)
	}

	noErr, _ := logBinding("goNoErr", func() { panic("boum") })
	func() {
		defer func() {
			if recover() == nil {
				t.Error("goNoErr : la panique doit repartir, faute d'erreur à renvoyer")
			}
		}()
		noErr.(func())()
	}()

	if _, err := logBinding("goPasFonction", 42); err == nil {
		t.Error("goPasFonction : erreur attendue")
	}

	out := buf.String()
	for _, want := range []string{"appel de goOk", "goFail : dossier introuvable",
		"panique : goPanic : runtime error: index out of range", "panique : goNoErr : boum"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q absent du journal :\n%s", want, out)
		}
	}
}
