# Installer

[← Sommaire](../README.md)

`ngblays-game-launcher-setup-<version>.exe` (fabriqué par `make setup`, voir [Compiler](compiler.md)) installe
NgBlays - Game Launcher pour l'utilisateur qui le lance, sans droits d'administrateur.

## Installation

1. **Dossier** : par défaut `%LOCALAPPDATA%\Programs\ngblays-game-launcher`, modifiable. L'appli range ses
   réglages, ses jaquettes et son journal dans ce dossier (voir [Fichiers de l'appli](donnees.md)).
   L'installeur vérifie donc qu'il peut y écrire, et refuse un dossier protégé comme Program Files.
2. **Composants** :
   - NgBlays - Game Launcher (obligatoire) ;
   - raccourci dans le menu Démarrer (coché) ;
   - raccourci sur le Bureau (coché).
3. **Fin** : la case « Lancer NgBlays - Game Launcher » démarre l'appli.

L'appli apparaît ensuite dans Paramètres de Windows > Applications installées, avec sa version.

Au démarrage, l'installeur vérifie aussi :

- que Windows est en 64 bits ;
- que Microsoft Edge WebView2 Runtime est présent : l'appli s'en sert pour s'afficher. Il est fourni
  avec Windows 11 et les Windows 10 à jour. S'il manque, l'installeur propose d'ouvrir la page de
  téléchargement de Microsoft. L'installation continue dans tous les cas.

## Mise à jour

Lancer le setup de la nouvelle version : il propose le dossier de l'installation précédente. Garder ce
dossier conserve les réglages et les jaquettes.

Si l'appli est ouverte, même cachée à côté de l'horloge, l'installeur demande de la fermer : clic
droit sur son icône, puis Quitter, puis Réessayer.

Les premières versions s'appelaient `GameLauncher.exe`. Installée par-dessus, la nouvelle version
supprime l'ancien exe et son entrée dans Applications installées, refait les raccourcis et reporte le
démarrage avec Windows sur `ngblays-game-launcher.exe`.

## Mise à jour depuis l'appli

L'appli sait se mettre à jour elle-même, quand tu le demandes (Paramètres > À propos, voir
[Mises à jour](parametres.md#mises-à-jour)) : elle télécharge le setup de la nouvelle version, le lance
sans fenêtre puis se ferme :

```bat
ngblays-game-launcher-setup-<version>.exe /S /UPDATE [/HIDDEN] /D=<dossier de l'appli>
```

- `/UPDATE` attend que l'appli soit fermée (30 secondes au plus), ne recrée pas un raccourci que tu as
  supprimé, et relance l'appli à la fin ;
- `/HIDDEN` la relance sans ouvrir sa fenêtre (elle était cachée ou réduite).

## Désinstallation

Depuis Applications installées, ou avec `uninstall.exe` dans le dossier de l'appli.

| Toujours supprimé | Seulement si « Réglages, jaquettes et journaux » est coché (décoché par défaut) |
|---|---|
| `ngblays-game-launcher.exe`, `uninstall.exe` | `settings.json`, `games.json`, `covers.json`, `details.json` |
| `webview\` (cache de la fenêtre), `updates\` | `covers\` |
| raccourcis du menu Démarrer et du Bureau | journaux du dossier `logs\` de l'appli |
| entrée de Applications installées | |
| démarrage avec Windows, s'il était activé | |

Le dossier lui-même n'est supprimé que s'il est vide. Un journal rangé dans un autre dossier (choisi dans
les paramètres) n'est pas touché.

## Sans fenêtre

```bat
ngblays-game-launcher-setup-0.2.0.0.exe /S                       :: installation silencieuse, dossier par défaut
ngblays-game-launcher-setup-0.2.0.0.exe /S /D=D:\Jeux\ngblays-game-launcher
"%LOCALAPPDATA%\Programs\ngblays-game-launcher\uninstall.exe" /S   :: désinstallation, réglages gardés
```

`/D=` doit être le dernier paramètre, sans guillemets. En mode silencieux, les deux raccourcis sont
créés, et si l'appli est ouverte l'installation s'arrête.
