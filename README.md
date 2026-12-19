# NgBlays - Game Launcher

Un launcher Windows qui regroupe dans une seule bibliothèque les jeux **Steam**, **Epic Games**,
**Ubisoft Connect**, **Battle.net**, les jeux **Windows** (Microsoft Store, appli Xbox) et les jeux
installés à la main.

## Démarrage rapide

Compiler (il faut seulement Docker, sous Linux ou WSL) :

```sh
make all            # tests + exe + installeur -> dist/ngblays-game-launcher.exe et dist/ngblays-game-launcher-setup-<version>.exe
```

Lancer `dist/ngblays-game-launcher-setup-<version>.exe` : il installe l'appli pour toi seul, sans droits
d'administrateur, par défaut dans `%LOCALAPPDATA%\Programs\ngblays-game-launcher` (voir
[Installer](docs/installer.md)). Sans installeur, `dist/ngblays-game-launcher.exe` marche aussi seul : le copier
dans un dossier à lui, où tu as les droits d'écriture (pas dans Program Files), et le lancer.

## Documentation

| Page | Contenu |
|---|---|
| [Utiliser](docs/utilisation.md) | la fenêtre, la bibliothèque, le mode console, la manette, les raccourcis clavier |
| [Paramètres](docs/parametres.md) | les rubriques des paramètres, système (zone de notification, démarrage avec Windows, veille), apparence |
| [Comment les jeux sont trouvés](docs/detection-des-jeux.md) | Steam, Epic, Ubisoft Connect, Battle.net, Windows, autres jeux, choix de l'exe |
| [Jaquettes et fiches](docs/jaquettes-et-fiches.md) | d'où viennent les images et les textes, cache local, recherche sur le Steam Store |
| [Fichiers et journal](docs/donnees.md) | ce que l'appli écrit à côté de son exe, le journal |
| [Installer](docs/installer.md) | installeur, mise à jour, désinstallation |
| [Compiler](docs/compiler.md) | `make`, version, icône, installeur, tests, CI et releases |
| [Organisation du code](docs/architecture.md) | les packages de `internal/` et leurs dépendances |
