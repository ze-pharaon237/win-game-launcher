# Game Launcher

Un launcher Windows qui regroupe dans une seule bibliothèque les jeux **Steam**, **Epic Games**,
**Ubisoft Connect**, **Battle.net**, les jeux **Windows** (Microsoft Store, appli Xbox) et les jeux
installés à la main.

## Compiler

Il faut seulement Docker, sous Linux ou WSL :

```sh
./build.sh          # tests + compilation  -> dist/GameLauncher.exe
./build.sh test     # tests seulement
```

Tout se passe dans un conteneur jetable `golang:1.26-bookworm`. Aucun outil de développement n'est
nécessaire sous Windows.

La version est dans `version.go` (affichée dans Paramètres > À propos et dans les propriétés de
l'exe). L'icône vient de `logo.jpeg` : `tools/mkicon` en retire le fond, la recadre et en tire
`ui/logo.png` et les tailles de `winres/` ; `build.sh` les intègre à l'exe avec `go-winres`. Après un
changement de logo :

```sh
docker run --rm -u "$(id -u):$(id -g)" -e HOME=/tmp -v "$PWD":/src -w /src golang:1.26-bookworm \
  go run tools/mkicon/main.go
```

## Utiliser

Copier `dist/GameLauncher.exe` dans un dossier à lui, où tu as les droits d'écriture (pas dans
Program Files), et le lancer. Il ne s'installe pas.
Il utilise Microsoft Edge WebView2 Runtime, qui est déjà présent dans Windows 10 et 11.

- Pas de barre de titre Windows : l'en-tête de l'appli la remplace. Glisser l'en-tête déplace la fenêtre
  (l'ancrage sur les côtés de l'écran marche), un double-clic l'agrandit ; réduire, agrandir et fermer
  sont à droite de « Paramètres ». Les bords redimensionnent la fenêtre comme d'habitude.
- Double-clic ou **▶ Jouer** : lance le jeu, avec une courte animation (sa jaquette et son titre en grand
  sur son image). La fenêtre se réduit ensuite dans la barre des tâches, comme le launcher Epic
  (désactivable dans les paramètres, « Lancement ») ; elle ne revient pas toute seule à la fin de la partie
- **Récemment lancés** : les derniers jeux lancés depuis l'appli, en grandes cartes au-dessus des
  jaquettes (onglet « Tous », sans recherche). Le tri « Dernier lancement » les range dans le même ordre
- Clic sur un jeu : sa fiche (grande image, logo, description, genres, développeur, date de sortie,
  taille du dossier), `Échap` pour la fermer
- ✎ : renommer, choisir l'exécutable, masquer le jeu
- 📁 : ouvrir le dossier d'installation
- ☆ : ajouter aux favoris. Les favoris passent en tête quel que soit le tri, et ont leur onglet « ★ Favoris »
- `Ctrl+F` : rechercher, `F5` : relancer la détection
- Barre au-dessus des jeux : tri (nom, launcher, date d'installation), vue jaquettes ▦ ou liste ☰,
  taille des jaquettes de 120 à 480 px (aussi `Ctrl` + molette, `Ctrl +` / `Ctrl -`, `Ctrl 0` pour la taille normale).
  En vue liste, un clic sur le titre d'une colonne trie par cette colonne. Ces choix sont gardés dans
  `settings.json`.
  La date d'installation est la date de création du dossier du jeu (celle de la copie pour un jeu déplacé).
- ⛶ ou `F11` : plein écran, en **mode console** (la fenêtre couvre tout l'écran, sans changer la
  résolution), `Échap` pour en sortir. Les jeux défilent de gauche à droite en bas de l'écran (flèches,
  molette ou clic), la fiche du jeu sélectionné s'affiche au-dessus sur sa grande image. `Entrée` ou
  double-clic : jouer ; `↑` : boutons de la fiche, `↓` : retour aux jeux. L'appli se rouvre en plein
  écran si elle a été fermée ainsi.

### À la manette

Une manette Xbox (ou compatible) branchée est reconnue au premier appui sur un bouton. Un bandeau en bas
de la fenêtre rappelle les boutons ; la souris le fait disparaître.

| Bouton | Bibliothèque | Mode console | Fiche, fenêtre ✎ et paramètres |
|---|---|---|---|
| Croix ou stick gauche | choisir un jeu | gauche / droite : jeu ; haut : boutons de la fiche | élément précédent / suivant (gauche / droite changent une liste déroulante) |
| A | jouer | jouer (ou le bouton choisi) | valider |
| B | | retour aux jeux | fermer / retour à la bibliothèque |
| Y | favori | favori | |
| X | modifier (✎) | modifier (✎) | |
| LB / RB | onglet précédent / suivant | onglet précédent / suivant | rubrique précédente / suivante (paramètres) |
| LT / RT | taille des jaquettes | | |
| View | jaquettes ↔ liste | | |
| Menu | plein écran | quitter le plein écran | |

La manette est ignorée quand la fenêtre n'est pas au premier plan, par exemple pendant une partie.
- **⚙ Paramètres** : une rubrique par page, choisie dans le menu de gauche (LB / RB à la manette).
  - Bibliothèques : une rubrique par launcher (activable, avec ses dossiers, ou ses AppId pour Windows)
    et « Autres jeux ». La pastille d'un launcher désactivé est vide.
  - Application : lancement, système, apparence, mode console, raccourcis clavier, jaquettes, jeux
    masqués, journal, et « À propos » (version, fichier des paramètres).
  - « Par défaut », à côté d'un réglage, remet sa valeur par défaut ; grisé, le réglage l'a déjà.
  - Rien n'est appliqué avant « Enregistrer et rechercher les jeux » ; la barre du bas signale les
    modifications non enregistrées.

### Système

Dans Paramètres > Système :
- **Icône à côté de l'horloge** (activée par défaut). Clic : ouvre la fenêtre. Clic droit : ouvrir, mode
  console, quitter. Survol : nombre de jeux et dernier jeu lancé.
  - **Le bouton × garde l'appli ouverte** : la fenêtre se cache dans la zone de notification ; pour
    quitter, clic droit sur l'icône → Quitter.
  - **Le bouton — cache la fenêtre** dans la zone de notification, y compris la réduction au lancement
    d'un jeu.
- **Lancer avec Windows** : une valeur `GameLauncher` dans
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (sans droits d'administrateur), retirée quand
  l'option est désactivée. Si l'exe est déplacé, le chemin est corrigé au lancement suivant.
  - **Démarrer caché** : lancée avec Windows, l'appli reste dans la zone de notification (sans l'icône :
    réduite dans la barre des tâches).
- **Pas de mise en veille en mode console**, et en option l'écran gardé allumé : seulement tant que le mode
  console est affiché ; la fenêtre réduite pendant une partie, Windows peut de nouveau se mettre en veille.
  Les réglages d'alimentation ne sont pas modifiés.

L'appli ne s'ouvre qu'une fois par dossier : relancer `GameLauncher.exe` fait réapparaître la fenêtre
déjà ouverte, même cachée.

Les boutons « Parcourir… » ouvrent la fenêtre de choix de dossier de l'Explorateur Windows, sur le
dossier déjà indiqué s'il y en a un.

### Apparence

Chaque effet se désactive dans les paramètres, « Apparence » et « Mode console » :
- animation au lancement d'un jeu ;
- couleur propre à chaque jeu, tirée de sa jaquette : halo au survol, lueur de la fiche, lumière et
  sélection du mode console, barre de lancement ;
- jaquettes en relief : la carte penche vers la souris, avec un reflet ;
- apparition des jaquettes en cascade, au chargement et au changement d'onglet ;
- mode console : forme de la bande (plate, arc ou carrousel 3D, une seule à la fois), vague (pas avec le
  carrousel), profondeur de champ, inertie (et flou de mouvement, désactivé par défaut), fond et fiche qui
  glissent dans le sens du déplacement, reflet au sol (le jeu sélectionné se pose sur son reflet) ;
  surélévation du jeu sélectionné, son agrandissement et celui de ses voisins, réglables ;
- fond animé en mode console : l'image du jeu zoome et glisse lentement ;
- rangée « Récemment lancés ».

Un jeu sans image a une carte à son nom, sur un fond propre à chaque jeu avec ses initiales en filigrane.

Tout ce que l'appli écrit est dans son propre dossier, à côté de `GameLauncher.exe` : supprimer ce
dossier supprime l'appli entièrement.

| Fichier | Contenu |
|---|---|
| `settings.json` | réglages, corrections des jeux, date du dernier lancement de chaque jeu |
| `covers.json` | jeu Steam trouvé pour chaque nom de jeu (recherche de jaquettes) |
| `details.json` | textes des fiches de jeux venus du Steam Store et du Microsoft Store |
| `covers\` | images des jaquettes, et fonds, logos et icônes des fiches (`hero-…`, `logo-…`, `icon-…`) |
| `webview\` | données de la fenêtre (WebView2) |
| `game-launcher-AAAA-MM-JJThh.log` | journal (dossier modifiable) |

Les premières versions rangeaient `settings.json` et `covers.json` dans `%APPDATA%\GameLauncher` et
`%LOCALAPPDATA%\GameLauncher` : ils sont repris au premier lancement, et le journal signale ces anciens
dossiers, à supprimer à la main.

Chaque jeu porte une étiquette : le nom du launcher, ou pour les « autres jeux » le nom du dossier
configuré (`D:\Games\gOg` → « gOg »). Il y a un onglet par étiquette présente, donc un launcher
désactivé n'a pas d'onglet.

## Journal

Un fichier par heure, `game-launcher-AAAA-MM-JJThh.log`, par défaut à côté de `GameLauncher.exe`.
Le dossier et le niveau (`debug`, `info`, `warn`, `error`) se règlent dans les paramètres. En `warn`,
on y voit les dossiers ignorés et pourquoi ; en `debug`, chaque jeu trouvé avec son exe.

## Comment les jeux sont trouvés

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

## Fiches des jeux

La fiche se remplit en arrière-plan à son ouverture (ou quand un jeu est sélectionné en mode console) :
- **textes** : catalogue du launcher Epic pour un jeu Epic (description, développeur), le Microsoft Store
  pour un jeu Windows (description, genres, éditeur, date de sortie), sinon le Steam
  Store en français (`store.steampowered.com/api/appdetails`, sans compte) pour un jeu Steam ou un jeu
  trouvé sur Steam par son nom. Gardés dans `details.json` ; un jeu sans fiche Steam n'est redemandé
  qu'au bout de 3 jours ;
- **images** : fond (`library_hero`) et logo du jeu Steam, repris d'abord du cache du client Steam,
  sinon téléchargés une fois dans `covers\` ; pour un jeu Epic, l'image large et le logo de son catalogue ;
  pour un jeu Windows, la grande image du Store (`SuperHeroArt`) et son icône carrée, affichée à côté du
  titre (le Store n'a pas de logo détouré) ;
- **taille du dossier** : calculée à l'ouverture de la fiche, gardée jusqu'à la fermeture de l'appli.

Un jeu trouvé nulle part a une fiche simple : sa jaquette floutée en fond (ou son dégradé), son nom et
les informations locales.

## Jaquettes

Chaque image est téléchargée une seule fois dans `covers\`, puis servie à la fenêtre par un petit
serveur local (`127.0.0.1`, port choisi au démarrage, il ne sert que ces images). Une actualisation ne
fait aucun appel réseau pour les images déjà présentes. Les images des jeux disparus sont supprimées.

Pendant le téléchargement ou la recherche, la carte du jeu affiche un reflet qui la balaie et
« ⟳ Recherche de la jaquette », et le haut de la fenêtre le nombre de jaquettes en cours. Quand le
Steam Store limite les requêtes, ce compteur passe en orange avec le temps restant avant la reprise.
Une carte au dégradé immobile est un jeu dont la jaquette est introuvable.

Pour un jeu Steam (ou trouvé sur Steam par son nom), l'image vient, dans l'ordre :
1. du cache du client Steam sur le disque (`appcache\librarycache`), sans réseau ;
2. des adresses exactes données par l'API Steam (`IStoreBrowseService/GetItems`, 50 jeux par
   requête). Les jeux récents rangent leurs images sous un identifiant : l'adresse classique répond 404 ;
3. des adresses classiques du CDN, puis de l'image horizontale en dernier recours.

Epic : image indiquée par le cache du catalogue du launcher Epic (nouveau ou ancien format).

Windows : l'image verticale du Microsoft Store (`Poster`, réduite à 600 px de large par le serveur
d'images), sinon l'image carrée (`BoxArt`).

Pour les jeux sans jaquette, si l'option est activée, le nom du jeu est cherché sur le Steam Store
(`store.steampowered.com/api/storesearch`). Un résultat n'est retenu que si son nom correspond :
1. identique aux symboles près (« Far Cry® 6 ») ;
2. identique sans la mention d'édition en fin de nom (« Age of Empires IV: Anniversary Edition ») ;
3. à une lettre près (deux pour les noms de 20 lettres et plus), sur un nom d'au moins 10 lettres, avec
   les mêmes numéros : « Horizon Forbiden West » oui, « Alan Wake » pour « Alan Wake 2 » non.

Steam ne corrige pas les fautes de frappe : on essaie donc aussi le nom découpé, le nom de l'exe
(`RocketLeague.exe` → « Rocket League »), la partie avant « - » ou « : », puis les premiers mots (6
recherches au plus par jeu). Si Steam limite les requêtes, on attend une minute. Un jeu introuvable
n'est recherché à nouveau qu'au bout de 3 jours ; le renommer relance la recherche.

Pour tester contre le vrai Steam Store : `go test -tags live -run TestLiveCovers -v` (dans le conteneur).

## Raccourcis clavier

Réglables dans Paramètres > Raccourcis clavier (clic dans la case, puis la touche ou la combinaison) :

| Raccourci | Par défaut | Action |
|---|---|---|
| Plein écran | `F11` | mode console |
| Compteur d'images | `F3` | images par seconde et image la plus longue, en bas à gauche |
| Afficher la fenêtre | `Ctrl+Alt+G` | partout dans Windows, même fenêtre réduite : elle revient au premier plan |

Une lettre, un chiffre ou une flèche demande Ctrl, Alt ou Win. Un raccourci global déjà pris par un autre
programme est refusé à l'enregistrement.
