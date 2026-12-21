package ui

import (
	"strings"
	"testing"
)

func TestPageInlinesFiles(t *testing.T) {
	for name, tag := range map[string]string{"style.css": cssTag, "log.js": logJSTag, "app.js": appJSTag} {
		if strings.Count(indexHTML, tag) != 1 {
			t.Errorf("index.html doit appeler %s une fois : %s", name, tag)
		}
	}
	for name, body := range map[string]string{"log.js": logJS, "app.js": appJS} {
		if strings.Contains(strings.ToLower(body), "</script") {
			t.Errorf("%s contient </script> : la page intégrée serait coupée", name)
		}
	}
	if strings.Contains(strings.ToLower(styleCSS), "</style") {
		t.Error("style.css contient </style>")
	}

	page := Page("1.2.3.4")
	for _, tag := range []string{cssTag, logJSTag, appJSTag, "%%LOGO%%", "%%VERSION%%"} {
		if strings.Contains(page, tag) {
			t.Errorf("la page contient encore %q", tag)
		}
	}
	for _, want := range []string{"Version 1.2.3.4", "data:image/png;base64,", "window.onScanDone", ".toast.error", "goLog"} {
		if !strings.Contains(page, want) {
			t.Errorf("la page ne contient pas %q", want)
		}
	}
	// Ordre d'origine : CSS dans l'en-tête, journal avant le script principal.
	if i, j := strings.Index(page, "goLog"), strings.Index(page, "window.onScanDone"); i > j {
		t.Error("log.js doit passer avant app.js")
	}
}
