# Comment les jeux sont trouvés

[← Sommaire](../README.md)

La liste du dernier scan est gardée dans `games.json` : elle s'affiche dès l'ouverture de l'appli, et la
recherche, lancée aussitôt en arrière-plan, la remplace (le message « Recherche des jeux… » reste affiché
en haut pendant ce temps). Un disque de jeux en veille ou sur le réseau ne retarde donc plus l'affichage.

**Steam** : le dossier de Steam (trouvé dans le registre, ou indiqué dans les paramètres), puis
toutes les bibliothèques de `steamapps\libraryfolders.vdf` et celles ajoutées à la main. Chaque
`appmanifest_*.acf` correspond à un jeu, qui est lancé par `steam://rungameid/<id>`.

**Epic** :
1. Les données du launcher Epic : il connaît le jeu et son emplacement. Si le jeu y est bien, il est
   lancé par le launcher Epic (`com.epicgames.launcher://apps/…?action=launch`). Deux formats, reconnus
   tout seuls :
   - **nouveau launcher** (sorti en octobre 2026, `com.epicgames.eglv2`) : `%LOCALAPPDATA%\com.epicgames.eglv2`,
     indiqué par `HKCU\Software\Epic Games\EpicGamesLauncher\AppDataPath`. Les jeux installés sont dans
     `installations.jsonl` (une ligne ajoutée à chaque changement : on garde le dernier état de chaque
     installation, sans les DLC) ;
   - **ancien launcher** : `%ProgramData%\Epic\EpicGamesLauncher\Data\Manifests\*.item`.

   Si les deux existent (migration), le nouveau passe en premier.
2. Les dossiers configurés, jusqu'à 3 niveaux de profondeur. Chaque jeu Epic contient un dossier
   caché `.egstore`. Son identifiant vient de `.egstore\*.mancpn` (ancien launcher seulement) ou, à
   défaut, des données du launcher : même dossier, puis `.egstore\<installation>.manifest`, puis même
   nom de dossier. Si le launcher ne connaît pas le jeu à cet endroit (jeu déplacé à la main), il est
   lancé directement par son `.exe`. Sinon il est reconnu par son dossier seul.

Les noms et jaquettes Epic viennent du cache du catalogue du launcher : `cache\prod\catalog-cache.json`
(nouveau) ou `Catalog\catcache.bin` (ancien). Les serveurs d'Epic exigent un compte connecté : sans ce
cache, pas de jaquette Epic. Il est rempli quand le launcher Epic a affiché ta bibliothèque.

Le dossier de données du launcher Epic peut être indiqué dans les paramètres s'il n'est pas trouvé
tout seul. Un jeu d'abord reconnu par son dossier puis par son identifiant Epic garde ses corrections
(nom, exe, masqué).

**Ubisoft Connect** : les dossiers configurés (le dossier du launcher fonctionne : seul `games` est
parcouru), plus, si l'option est cochée, le registre (`HKLM\SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs`).
Les jeux du registre sont lancés par `uplay://launch/<id>/0`, ceux des dossiers par leur exe.

**Battle.net** : les dossiers configurés, plus, si l'option est cochée, les programmes du registre
désinstallés par le « Blizzard Uninstaller ». Un dossier contenant `.build.info` est un jeu Battle.net
partout. Lancement par `<Jeu> Launcher.exe`, qui passe par Battle.net.

**Windows** (Microsoft Store, appli Xbox) : les jeux ajoutés à la main dans les paramètres par leur
AppId, de la forme `Paquet_éditeur!App` (par exemple `ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game`).
Pour le trouver : `Get-StartApps` dans PowerShell, colonne `AppID`. Un raccourci collé
(`shell:AppsFolder\…`) est accepté ; un AppId mal formé est refusé à l'enregistrement.
- lancement par `explorer.exe shell:AppsFolder\<AppId>`, comme depuis le menu Démarrer ;
- nom, jaquette et fiche : catalogue du Microsoft Store
  (`displaycatalog.mp.microsoft.com/v7.0/products/lookup`, sans compte, en français), retrouvé par le nom
  de paquet (la partie avant `!`). Le nom affiché perd la mention de plateforme (« Roblox - Windows » →
  « Roblox »). Tant que le Store n'a pas répondu, le nom vient de l'AppId (« Roblox GDK ») ; un jeu inconnu
  du Store garde ce nom (✎ pour le renommer) et sa jaquette est cherchée sur Steam ;
- dossier d'installation : demandé à Windows (`GetPackagesByPackageFamily`, `GetPackagePathByFullName`),
  pour 📁, la date d'installation et la taille. Les jeux de l'appli Xbox sont dans `C:\XboxGames\<jeu>\Content` ;
  ceux de `C:\Program Files\WindowsApps` ne sont pas toujours lisibles (taille inconnue). Un jeu que
  Windows ne trouve pas reste affiché, et le journal le signale.

Chaque launcher peut être désactivé dans les paramètres.

**Autres jeux** : chaque sous-dossier d'un dossier configuré est un jeu. Sont mis à part :
- les dossiers déjà trouvés par une boutique ;
- les dossiers d'un launcher (`upc.exe`, `Battle.net Launcher.exe`…), ignorés. Pour Ubisoft, seul le
  sous-dossier `games` est parcouru ;
- les dossiers qui regroupent des jeux : nommés `Games`/`Jeux`, contenant un jeu déjà trouvé, ou dont
  des sous-dossiers portent la marque d'une boutique (`.build.info`, `.egstore`). Ils sont parcourus à
  leur tour. Un jeu sans exe à sa racine (`Far Cry 6\bin\FarCry6.exe`) reste un seul jeu.

Un nom de dossier collé est découpé : `WorldWarZ` → « World War Z ».

Pour l'exécutable, on liste les `.exe` niveau par niveau jusqu'à 6 (et 2 niveaux au-delà du premier exe
plausible). On écarte les installeurs, redistribuables, anti-triche, outils de crash et les contenus
bonus (dossiers ou exe dont un mot est artbook, soundtrack, OST, guide, manual…). Puis on note chaque candidat :
- son nom ressemble au nom du dossier (`Hollow_Knight` → `hollow_knight.exe`, sigle compris : `GTAV…`) ;
- il est proche de la racine ;
- il est gros ;
- il n'a pas l'air d'un outil (`launcher`, `config`, `editor`…) ;
- `start_protected_game.exe`, le lanceur standard d'EasyAntiCheat, passe devant l'exe du jeu.

Si le choix est mauvais, ✎ permet de choisir parmi les candidats ; ce choix est conservé.

Un jeu lancé directement démarre dans son propre dossier. Certains jeux Epic refusent de démarrer
sans passer par le launcher Epic. Dans ce cas, il faut qu'Epic les retrouve : dans le launcher,
« Installer », choisir le dossier parent du jeu, et Epic vérifie les fichiers au lieu de tout
retélécharger.

## Nouveaux jeux détectés tout seuls

Avec « Ajouter tout seuls les jeux installés » (Paramètres > Système, activé par défaut), l'appli
surveille les endroits où un nouveau jeu apparaît :

| Où | Ce qui est surveillé |
|---|---|
| Dossiers configurés (autres jeux, dossiers Epic, Ubisoft, Battle.net) | seulement leur **premier niveau** : un dossier ajouté, retiré ou renommé. Une sauvegarde écrite dans le dossier d'un jeu ne compte pas |
| Steam | `appmanifest_*.acf` et `libraryfolders.vdf` dans `steamapps` de chaque bibliothèque |
| Epic | `installations.jsonl` (nouveau launcher) ou `Manifests\*.item` (ancien) |
| Ubisoft Connect | `HKLM\SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs` |
| Battle.net | les programmes installés (`…\CurrentVersion\Uninstall`, 32 et 64 bits) : toute installation compte |

Les changements sont regroupés : la recherche part 20 secondes après le dernier changement, au plus tard
3 minutes après le premier (un téléchargement Steam réécrit sans arrêt son `appmanifest`), et jamais moins
d'une minute après la précédente. Si la liste n'a pas changé, la fenêtre n'est pas touchée.

Un jeu copié ou décompressé dans un dossier surveillé : son dossier apparaît tout de suite, son exe parfois
bien plus tard. Tant que ce dossier ne donne pas de jeu, la recherche est refaite de temps en temps (toutes
les minutes, puis toutes les 3, puis toutes les 10), pendant 6 heures au plus.

Les jeux Windows (Microsoft Store, appli Xbox) ne sont pas surveillés : ils sont ajoutés à la main par leur
AppId.

La liste des endroits surveillés est remise à jour après chaque recherche (nouvelle bibliothèque Steam,
dossier ajouté dans les paramètres…). Un endroit impossible à surveiller (dossier réseau qui ne le permet
pas, clé absente du registre) est noté une fois dans le journal (source `watch`) : ses nouveaux jeux
restent à chercher avec `F5`.
