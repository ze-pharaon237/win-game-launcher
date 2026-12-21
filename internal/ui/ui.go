// Package ui fournit la page de l'appli, intégrée à l'exe : web/index.html (le balisage),
// web/style.css, web/log.js (journal des erreurs de la page) et web/app.js (le reste du script).
package ui

import (
	_ "embed"
	"encoding/base64"
	"strings"
)

// La page est chargée par SetHtml, sans adresse d'où charger un fichier : Page remplace les
// balises qui appellent style.css, log.js et app.js par leur contenu. Telle quelle, index.html
// s'ouvre aussi dans un navigateur, à côté de ses fichiers (tests de la page, tests/ui).
const (
	cssTag   = `<link rel="stylesheet" href="style.css">`
	logJSTag = `<script src="log.js"></script>`
	appJSTag = `<script src="app.js"></script>`
)

var (
	//go:embed web/index.html
	indexHTML string
	//go:embed web/style.css
	styleCSS string
	//go:embed web/log.js
	logJS string
	//go:embed web/app.js
	appJS string
)

// logoPNG : le logo détouré (tools/mkicon), affiché dans l'en-tête et « À propos ».
//
//go:embed web/logo.png
var logoPNG []byte

// Page renvoie la page de l'appli : CSS et scripts intégrés, avec le logo (en data:) et la version.
func Page(version string) string {
	page := strings.NewReplacer(
		cssTag, "<style>\n"+styleCSS+"</style>",
		logJSTag, "<script>\n"+logJS+"</script>",
		appJSTag, "<script>\n"+appJS+"</script>",
	).Replace(indexHTML)
	return strings.NewReplacer(
		"%%LOGO%%", "data:image/png;base64,"+base64.StdEncoding.EncodeToString(logoPNG),
		"%%VERSION%%", version,
	).Replace(page)
}
