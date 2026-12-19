//go:build !windows

package app

import "fmt"

// Run : le launcher ne tourne que sous Windows. Ce fichier sert seulement à
// pouvoir lancer les tests des autres packages depuis Linux.
func Run() {
	fmt.Println(appName + " ne fonctionne que sous Windows.")
}
