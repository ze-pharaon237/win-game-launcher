package main

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:embed ui/index.html
var indexHTML string

// logoPNG : le logo détouré (tools/mkicon), affiché dans l'en-tête et « À propos ».
//
//go:embed ui/logo.png
var logoPNG []byte

// pageHTML : la page de l'appli, avec le logo intégré (la page est chargée par SetHtml,
// sans adresse d'où charger une image) et la version.
func pageHTML() string {
	return strings.NewReplacer(
		"%%LOGO%%", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(logoPNG),
		"%%VERSION%%", appVersion,
	).Replace(indexHTML)
}
