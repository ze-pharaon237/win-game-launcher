# Utiliser

[← Sommaire](../README.md)

Copier `dist/ngblays-game-launcher.exe` dans un dossier à lui, où tu as les droits d'écriture (pas dans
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

Chaque jeu porte une étiquette : le nom du launcher, ou pour les « autres jeux » le nom du dossier
configuré (`D:\Games\gOg` → « gOg »). Il y a un onglet par étiquette présente, donc un launcher
désactivé n'a pas d'onglet.

Les réglages sont décrits dans [Paramètres](parametres.md), les raccourcis réglables dans
[Raccourcis clavier](#raccourcis-clavier).

## À la manette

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

La manette est ignorée quand la fenêtre n'est pas au premier plan, par exemple pendant une partie, sauf le
bouton Xbox s'il est activé (ci-dessous).

### Bouton Xbox

Dans Paramètres > Raccourcis > Manette (désactivé par défaut), le bouton rond lumineux au centre de la
manette affiche ou réduit la fenêtre depuis n'importe où, même pendant une partie : il la réduit si elle est
au premier plan, et la fait apparaître sinon (comme les raccourcis « Afficher » et « Réduire la fenêtre »
quand ils sont le même). Au choix, un appui suffit, ou il faut garder le bouton enfoncé de 0,5 à 3 secondes,
pour éviter un appui par erreur.

- **Autres programmes** : ce bouton sert aussi à la Xbox Game Bar (désactivable dans Paramètres Windows >
  Jeux > Xbox Game Bar), à Steam (Big Picture, menu en jeu ; réglable dans ses paramètres Manette) et à
  d'autres launchers ou outils de manette. Ils réagissent en même temps que l'appli : l'appli ne peut pas
  les en empêcher.
- **Manettes** : Xbox et compatibles seulement (XInput, 4 manettes au plus). Une manette PlayStation
  branchée directement n'est pas vue ; elle l'est si un outil la fait passer pour une manette Xbox
  (DS4Windows…), son bouton PS jouant alors ce rôle. Steam Input ne le fait que pour les jeux lancés par
  Steam.
- **Comment** : l'appli lit la manette 20 fois par seconde tant que l'option est activée (une manette
  branchée est vue au plus tard 2 secondes après), avec une fonction de `xinput1_4.dll` non documentée par
  Microsoft (`XInputGetStateEx`), la seule qui donne ce bouton.
- **Premier plan** : Windows ne laisse une appli passer au premier plan (ou le rendre proprement à la
  fenêtre suivante en se réduisant) que si elle vient de recevoir une touche ou un raccourci global, et un
  appui sur la manette n'en est pas un. L'appli enregistre donc un raccourci global interne, sur une touche
  qui n'existe sur aucun clavier (code 0xE8, sans Ctrl ni Alt), et le bouton simule l'appui sur cette
  touche : Windows l'avale (la fenêtre de devant ne reçoit rien) et l'appli passe au premier plan comme
  avec un raccourci clavier. Le relâchement de la touche part une fois l'appli au premier plan : c'est
  elle qui le reçoit.

## Raccourcis clavier

Réglables dans Paramètres > Raccourcis (clic dans la case, puis la touche ou la combinaison) :

| Raccourci | Par défaut | Action |
|---|---|---|
| Plein écran | `F11` | mode console |
| Compteur d'images | `F3` | images par seconde et image la plus longue, en bas à gauche |
| Afficher la fenêtre | `Ctrl+Alt+G` | partout dans Windows, même fenêtre réduite : elle revient au premier plan |
| Réduire la fenêtre | aucun | partout dans Windows, comme le bouton — de l'en-tête |

« Afficher » et « Réduire la fenêtre » peuvent être le même raccourci : il réduit la fenêtre si elle est au
premier plan, et la fait apparaître sinon.

Une lettre, un chiffre ou une flèche demande Ctrl, Alt ou Win. Un raccourci global déjà pris par un autre
programme est refusé à l'enregistrement. Pendant la saisie d'un raccourci, les raccourcis globaux de l'appli
sont suspendus.
