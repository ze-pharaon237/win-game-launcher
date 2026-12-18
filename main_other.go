//go:build !windows

package main

import "fmt"

// Le launcher ne tourne que sous Windows. Ce fichier sert seulement à pouvoir
// lancer les tests de lecture des fichiers Steam et Epic depuis Linux.
func main() {
	fmt.Println("Game Launcher ne fonctionne que sous Windows.")
}
