# Fichiers de l'appli et journal

[← Sommaire](../README.md)

Tout ce que l'appli écrit est dans son propre dossier, à côté de `ngblays-game-launcher.exe` : supprimer ce
dossier supprime l'appli entièrement.

| Fichier | Contenu |
|---|---|
| `settings.json` | réglages, corrections des jeux, date du dernier lancement de chaque jeu |
| `covers.json` | jeu Steam trouvé pour chaque nom de jeu (recherche de jaquettes) |
| `details.json` | textes des fiches de jeux venus du Steam Store et du Microsoft Store |
| `covers\` | images des jaquettes, et fonds, logos et icônes des fiches (`hero-…`, `logo-…`, `icon-…`) |
| `webview\` | données de la fenêtre (WebView2) |
| `logs\` | journal, `ngblays-game-launcher-AAAA-MM-JJThh.log` (dossier modifiable) |

Les premières versions rangeaient `settings.json` et `covers.json` dans `%APPDATA%\GameLauncher` et
`%LOCALAPPDATA%\GameLauncher` : ils sont repris au premier lancement, et le journal signale ces anciens
dossiers, à supprimer à la main.

## Journal

Un fichier par heure, `ngblays-game-launcher-AAAA-MM-JJThh.log`, par défaut dans le sous-dossier `logs\`
à côté de `ngblays-game-launcher.exe`.
Le dossier et le niveau (`debug`, `info`, `warn`, `error`) se règlent dans les paramètres. En `warn`,
on y voit les dossiers ignorés et pourquoi ; en `debug`, chaque jeu trouvé avec son exe.
