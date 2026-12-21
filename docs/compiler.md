# Compiler

[← Sommaire](../README.md)

Il faut seulement Docker et `make`, sous Linux ou WSL. `make` seul liste les cibles :

```sh
make build      # numéro de build + 1 dans VERSION, puis -> dist/ngblays-game-launcher.exe
make exe        # la même compilation, sans changer la version
make setup      # exe + dist/ngblays-game-launcher-setup-<version>.exe
make dist       # tests + go vet + setup + dist/ngblays-game-launcher-portable-<version>.exe
                #   + dist/SHA256SUMS.txt (ce que publie la release GitHub)
make all        # go mod tidy + tests + go vet + exe + setup
make test       # tests seulement
make test-ui    # tests de la page dans Chromium (Playwright)
make vet        # go vet pour Linux et pour Windows
make icons      # redessine les icônes depuis assets/logo.jpeg
make clean      # supprime l'exe, les setups, les portables et SHA256SUMS.txt (garde les réglages d'essai de dist/)
```

Chaque commande tourne dans un conteneur jetable (`docker run --rm`, image `golang:1.26-bookworm`), avec
ton utilisateur pour que les fichiers créés t'appartiennent. Le cache Go reste dans `.cache/` (`make
clean-cache` le vide). Aucun outil de développement n'est nécessaire sous Windows.

## Version

Une seule source : le fichier `VERSION` à la racine, de la forme `X.Y.Z.W`, comme Windows l'exige (`X.Y.Z`
la version, `W` le numéro de build, chaque nombre ≤ 65535). `main.go` le lit à la compilation (`go:embed`) :
version affichée dans Paramètres > À propos et notée dans le journal au démarrage. Le Makefile la reporte
dans les propriétés de l'exe (`go-winres` : `assets/winres/winres.json` n'en contient pas), dans le nom et
les propriétés du setup.

Seul `make build` augmente `W` de 1 avant de compiler ; `make exe`, `make setup`, `make dist` et `make all`
ne changent pas la version, la CI construit ainsi exactement celle du fichier. `X.Y.Z` se change à la main.
Pour publier, augmenter la version dans une PR (voir [CI et releases](#ci-et-releases)).

L'icône vient de `assets/logo.jpeg` : `make icons` (`tools/mkicon`) en retire le fond, la recadre et en tire
`internal/ui/web/logo.png`, les tailles de `assets/winres/` (que la compilation intègre à l'exe avec
`go-winres`) et `assets/ngblays-game-launcher.ico` (icône de l'installeur).

## Installeur

`installer/setup.nsi` est un script NSIS 3, compilé par `makensis` avec `make setup`. Il reçoit la version
(lue dans `VERSION`), l'exe et l'icône en paramètres. `makensis` tourne dans l'image
`ngblays-game-launcher-nsis` : l'image Go avec le paquet `nsis` en plus (`installer/Dockerfile`). `make
setup` la construit à la première compilation, puis Docker la garde en cache (`make nsis-image` la
reconstruit). Les avertissements de `makensis` sont traités comme des erreurs.

Ce que fait l'installeur : [Installer](installer.md).

## Tests

`make test` lance les tests de tous les packages (sous Linux, dans le conteneur), et `make vet` lance
`go vet` pour Linux puis pour Windows. Le code propre à Windows (`internal/app/*_windows.go`,
`internal/win`) n'a pas de tests : il est seulement compilé.

`make test-ui` ouvre la page (`internal/ui/web/index.html` et ses fichiers) dans Chromium, avec de
fausses fonctions `go*` (`tests/ui/stub.js`), et vérifie ce qu'elle affiche et ce qu'elle envoie à Go
(`tests/ui/test_page.py`) : liste du dernier scan puis résultat du scan, mises à jour, paramètres
enregistrés. L'image `ngblays-game-launcher-uitest` (`tests/ui/Dockerfile` : l'image Playwright de
Microsoft avec le paquet Python `playwright`) est construite au premier lancement. `make test-ui
ARGS=update` ne lance que les tests dont le nom contient « update ».

Pour tester la recherche de jaquettes contre le vrai Steam Store (réseau nécessaire) :

```sh
make test-live   # go test -tags live -run TestLiveCovers -v ./internal/media
```

## CI et releases

Tout passe par une PR de `develop` vers `main`. Trois workflows dans `.github/workflows/` lancent les
mêmes cibles `make` qu'en local, dans les mêmes conteneurs jetables :

| Workflow | Quand | Rôle |
|---|---|---|
| `version.yml` (vérification `version`) | PR ouverte, nouveau commit, label posé ou retiré | La version de `VERSION` doit être **plus grande** que celle de `main` (et pas déjà publiée). Avec le label **`sans-release`**, elle doit au contraire rester **identique** : pas de release au merge |
| `tests.yml` (vérification `tests`) | PR ouverte, nouveau commit | `make vet` et `make test` |
| `release.yml` | Merge sur `main` (ou à la main) | Si le tag `vX.Y.Z.W` n'existe pas : `make dist`, attestation de provenance des deux exe, release GitHub `vX.Y.Z.W` (tag créé sur le commit fusionné, notes générées à partir des PR) avec le setup, l'exe portable et `SHA256SUMS.txt`. Sinon (PR `sans-release`) : rien |

Une PR `sans-release` doit garder la version de `main` : ne pas y commiter le numéro augmenté par
`make build`.

Pour vérifier qu'un exe téléchargé vient bien de ce dépôt : `gh attestation verify <exe> --repo <propriétaire>/win-game-launcher`.

Réglages du dépôt sur GitHub (à faire une fois) :

- **Label** `sans-release` (Issues → Labels).
- **Règle de branche** (Settings → Rules → Rulesets, cible : branche par défaut) : *Require a pull request
  before merging* (0 approbation), *Require status checks to pass* avec `version` et `tests` et l'option
  *Require branches to be up to date before merging*, *Block force pushes*, *Restrict deletions*. Les
  vérifications n'apparaissent dans la liste qu'après avoir tourné une fois (ouvrir une première PR).
- **Settings → Actions → General** : rien à changer, chaque workflow déclare les droits dont il a besoin.

L'exe et le setup ne sont pas signés : SmartScreen peut afficher un avertissement au premier lancement
(« Informations complémentaires » → « Exécuter quand même »).

Voir aussi [l'organisation du code](architecture.md).
