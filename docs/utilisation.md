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

La manette est ignorée quand la fenêtre n'est pas au premier plan, par exemple pendant une partie.

## Raccourcis clavier

Réglables dans Paramètres > Raccourcis clavier (clic dans la case, puis la touche ou la combinaison) :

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
