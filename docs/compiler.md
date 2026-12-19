# Compiler

[← Sommaire](../README.md)

Il faut seulement Docker et `make`, sous Linux ou WSL. `make` seul liste les cibles :

```sh
make all        # go mod tidy + tests + go vet + exe + installeur
make build      # numéro de build + 1, puis -> dist/ngblays-game-launcher.exe
make setup      #   -> dist/ngblays-game-launcher-setup-<version>.exe (refait l'exe avant)
make dist       # tests + go vet + installeur + dist/SHA256SUMS.txt (fichiers à publier)
make test       # tests seulement
make vet        # go vet pour Linux et pour Windows
make icons      # redessine les icônes depuis assets/logo.jpeg
make clean      # supprime l'exe, les setups et SHA256SUMS.txt (garde les réglages d'essai de dist/)
```

Chaque commande tourne dans un conteneur jetable (`docker run --rm`, image `golang:1.26-bookworm`), avec
ton utilisateur pour que les fichiers créés t'appartiennent. Le cache Go reste dans `.cache/` (`make
clean-cache` le vide). Aucun outil de développement n'est nécessaire sous Windows.

La version est dans `internal/app/version.go` (affichée dans Paramètres > À propos, dans les propriétés
de l'exe et dans le nom du setup). Elle a la forme `X.Y.Z.W`, comme Windows l'exige : `X.Y.Z` la version,
à changer à la main, et `W` le numéro de build, chaque nombre ≤ 65535. Chaque `make build` (donc aussi
`make setup`, `make dist` et `make all`) augmente `W` de 1 dans `version.go` avant de compiler : le fichier
est modifié à chaque build, et le numéro est à commiter avec le reste. Les propriétés de l'exe reprennent
cette version : `assets/winres/winres.json` n'en contient pas. L'icône vient de `assets/logo.jpeg` : `make icons` (`tools/mkicon`) en
retire le fond, la recadre et en tire `internal/ui/web/logo.png`, les tailles de `assets/winres/` (que
`make build` intègre à l'exe avec `go-winres`) et `assets/ngblays-game-launcher.ico` (icône de
l'installeur).

## Installeur

`installer/setup.nsi` est un script NSIS 3, compilé par `makensis` avec `make setup`. Il reçoit la version
(lue dans `internal/app/version.go`), l'exe et l'icône en paramètres. `makensis` tourne dans l'image
`ngblays-game-launcher-nsis` : l'image Go avec le paquet `nsis` en plus (`installer/Dockerfile`). `make
setup` la construit à la première compilation, puis Docker la garde en cache (`make nsis-image` la
reconstruit). Les avertissements de `makensis` sont traités comme des erreurs.

Ce que fait l'installeur : [Installer](installer.md).

## Tests

`make test` lance les tests de tous les packages (sous Linux, dans le conteneur), et `make vet` lance
`go vet` pour Linux puis pour Windows. Les packages propres à Windows (`internal/app`, `internal/win`)
n'ont pas de tests : ils sont seulement compilés.

Pour tester la recherche de jaquettes contre le vrai Steam Store (réseau nécessaire) :

```sh
make test-live   # go test -tags live -run TestLiveCovers -v ./internal/media
```

Voir aussi [l'organisation du code](architecture.md).
