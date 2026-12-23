# Organisation du code

[← Sommaire](../README.md)

À la racine, seulement `main.go` (qui démarre l'appli), `VERSION` (la version, seule source), le
`Makefile`, `go.mod`, le README, ce dossier `docs/` et la CI (`.github/`). Le reste :

```
internal/
├── app/        l'appli : fenêtre WebView2, fonctions appelées par la page, scan et jaquettes
│               en arrière-plan ; assemble tous les autres packages
├── win/        tous les appels à Windows : fenêtre sans barre de titre, plein écran, raccourcis
│               globaux, bouton Xbox de la manette (XInput), icône de notification,
│               instance unique, démarrage avec Windows, anti-veille, choix de dossier,
│               registre, paquets du Microsoft Store,
│               surveillance des dossiers et du registre
├── config/     settings.json : réglages, raccourcis, corrections faites à la main
├── library/    la bibliothèque : réunit les jeux de toutes les sources, applique les corrections
├── sources/    une source de jeux par dossier
│   ├── steam/      bibliothèques Steam (libraryfolders.vdf, appmanifest_*.acf)
│   ├── epic/       données du launcher Epic, dossiers .egstore
│   ├── msstore/    jeux « Windows » (AppId), fiches du Microsoft Store
│   ├── launchers/  jeux Ubisoft Connect et Battle.net déclarés dans le registre
│   └── folders/    dossiers de jeux, choix de l'exe à lancer
├── media/      jaquettes (cache local et serveur), recherche sur le Steam Store, fiches des jeux
├── update/     nouvelle version : releases GitHub, téléchargement vérifié (SHA256SUMS.txt)
├── ui/         la page de l'appli, intégrée à l'exe : web/index.html (balisage), web/style.css,
│               web/log.js (journal des erreurs de la page), web/app.js, web/logo.png
├── game/       le type Game et les petits outils sur les noms de jeux
├── files/      petits outils sur les fichiers et les chemins
├── logging/    journal (un fichier par heure)
└── testutil/   aides communes aux tests
assets/         logo.jpeg, icônes de l'exe (winres/) et de l'installeur (ngblays-game-launcher.ico)
installer/      installeur NSIS 3 (setup.nsi) et l'image Docker qui le compile
tests/ui/       tests de la page dans Chromium (Playwright), avec un faux Go (stub.js)
```

`index.html` appelle `style.css`, `log.js` et `app.js` à côté d'elle : elle s'ouvre telle quelle dans un
navigateur (tests de la page). L'appli charge la page sans adresse (`SetHtml`) : `ui.Page` remplace ces
trois balises par le contenu des fichiers.

Les dépendances vont dans un seul sens : `app` utilise tout le reste, `library` utilise les
`sources`, et `win` ne connaît pas l'appli (`app` décide quoi faire de ses événements). Seuls `app`
et `win` sont propres à Windows ; les autres packages se testent sous Linux (`make test`).
