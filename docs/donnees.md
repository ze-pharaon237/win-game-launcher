# Fichiers de l'appli et journal

[← Sommaire](../README.md)

Tout ce que l'appli écrit est dans son propre dossier, à côté de `ngblays-game-launcher.exe` : supprimer ce
dossier supprime l'appli entièrement.

| Fichier | Contenu |
|---|---|
| `settings.json` | réglages, corrections des jeux, date du dernier lancement de chaque jeu |
| `games.json` | liste du dernier scan, affichée dès le démarrage en attendant le suivant |
| `covers.json` | jeu Steam trouvé pour chaque nom de jeu (recherche de jaquettes) |
| `details.json` | textes des fiches de jeux venus du Steam Store et du Microsoft Store |
| `covers\` | images des jaquettes, et fonds, logos et icônes des fiches (`hero-…`, `logo-…`, `icon-…`) |
| `webview\` | données de la fenêtre (WebView2) |
| `updates\` | nouvelle version téléchargée, en attente d'installation (retirée une fois installée) |
| `logs\` | journal, `ngblays-game-launcher-AAAA-MM-JJThh.log` (dossier modifiable) |

## Journal

Un fichier par heure, `ngblays-game-launcher-AAAA-MM-JJThh.log`, par défaut dans le sous-dossier `logs\`
à côté de `ngblays-game-launcher.exe`.
Le dossier et le niveau (`debug`, `info`, `warn`, `error`) se règlent dans les paramètres. En `warn`,
on y voit les dossiers ignorés et pourquoi ; en `debug`, chaque jeu trouvé avec son exe.

Chaque ligne indique sa `source` : la partie de l'appli qui l'a écrite. En plus de la recherche des jeux
(`steam`, `epic`, `folders`…) et des jaquettes (`covers`) :

| Source | Contenu |
|---|---|
| `app` | démarrage (avec la version), fermeture, paramètres enregistrés, jeux modifiés, système |
| `launch` | jeux lancés et comment |
| `watch` | changements dans les dossiers et launchers surveillés, surveillances impossibles |
| `update` | vérifications de version, téléchargements et installations des mises à jour |
| `gamepad` | bouton Xbox : lecture démarrée ou arrêtée, manettes illisibles ; en `debug`, chaque appui |
| `ui` | erreurs renvoyées à la fenêtre (celles des bandeaux rouges) ; en `debug`, chaque appel de la fenêtre à l'appli |
| `page` | erreurs JavaScript de la fenêtre, et ses `console.error` / `console.warn` |
| `go` | messages de la bibliothèque de la fenêtre (WebView2), y compris juste avant qu'elle ferme l'appli |

Une panique dans une action de la fenêtre est notée (`panique : …`, avec la pile) et revient comme une
erreur, sans fermer l'appli. Si l'appli plante malgré tout (panique ailleurs, erreur fatale de Go), le
message et la pile de chaque goroutine sont ajoutés à la fin du fichier de l'heure, après les lignes
habituelles.
