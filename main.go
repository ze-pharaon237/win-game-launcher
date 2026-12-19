// NgBlays - Game Launcher : regroupe dans une seule bibliothèque les jeux Steam, Epic Games,
// Ubisoft Connect, Battle.net, Windows (Microsoft Store, Xbox) et ceux des dossiers
// choisis. Le code est dans internal/ (voir docs/architecture.md).
package main

import (
	_ "embed"
	"strings"

	"gamelauncher/internal/app"
)

// version : une seule source, le fichier VERSION à la racine (X.Y.Z.W, W = numéro de build),
// lu à la compilation. Le Makefile le lit aussi : propriétés de l'exe, nom et propriétés du
// setup, numéro de build augmenté par make build.
//
//go:embed VERSION
var version string

func main() {
	v := strings.TrimSpace(version)
	if v == "" {
		panic("VERSION : fichier vide")
	}
	app.Run(v)
}
