// Package ui fournit la page de l'appli (web/index.html), intégrée à l'exe.
package ui

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

//go:embed web/index.html
var indexHTML string

// logoPNG : le logo détouré (tools/mkicon), affiché dans l'en-tête et « À propos ».
//
//go:embed web/logo.png
var logoPNG []byte

// Page renvoie la page de l'appli, avec le logo intégré (la page est chargée par
// SetHtml, sans adresse d'où charger une image) et la version.
func Page(version string) string {
	return strings.NewReplacer(
		"%%LOGO%%", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(logoPNG),
		"%%VERSION%%", version,
	).Replace(indexHTML)
}
