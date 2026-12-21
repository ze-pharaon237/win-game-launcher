# Organisation du code

[← Sommaire](../README.md)

À la racine, seulement `main.go` (qui démarre l'appli), `VERSION` (la version, seule source), le
`Makefile`, `go.mod`, le README, ce dossier `docs/` et la CI (`.github/`). Le reste :

```
internal/
├── app/        l'appli : fenêtre WebView2, fonctions appelées par la page, scan et jaquettes
│               en arrière-plan ; assemble tous les autres packages
├── win/        tous les appels à Windows : fenêtre sans barre de titre, plein écran, raccourcis
│               globaux, icône de notification, instance unique, démarrage avec Windows,
│               anti-veille, choix de dossier, registre, paquets du Microsoft Store
├── config/     settings.json : réglages, raccourcis, corrections faites à la main
├── library/    la bibliothèque : réunit les jeux de toutes les sources, applique les corrections
├── sources/    une source de jeux par dossier
│   ├── steam/      bibliothèques Steam (libraryfolders.vdf, appmanifest_*.acf)
│   ├── epic/       données du launcher Epic, dossiers .egstore
│   ├── msstore/    jeux « Windows » (AppId), fiches du Microsoft Store
│   ├── launchers/  jeux Ubisoft Connect et Battle.net déclarés dans le registre
│   └── folders/    dossiers de jeux, choix de l'exe à lancer
├── media/      jaquettes (cache local et serveur), recherche sur le Steam Store, fiches des jeux
├── ui/         la page de l'appli (web/index.html, web/logo.png), intégrée à l'exe
├── game/       le type Game et les petits outils sur les noms de jeux
├── files/      petits outils sur les fichiers et les chemins
├── logging/    journal (un fichier par heure)
└── testutil/   aides communes aux tests
assets/         logo.jpeg, icônes de l'exe (winres/) et de l'installeur (ngblays-game-launcher.ico)
installer/      installeur NSIS 3 (setup.nsi) et l'image Docker qui le compile
```

Les dépendances vont dans un seul sens : `app` utilise tout le reste, `library` utilise les
`sources`, et `win` ne connaît pas l'appli (`app` décide quoi faire de ses événements). Seuls `app`
et `win` sont propres à Windows ; les autres packages se testent sous Linux (`make test`).
