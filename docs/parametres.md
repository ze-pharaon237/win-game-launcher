# Paramètres

[← Sommaire](../README.md)

**⚙ Paramètres** : une rubrique par page, choisie dans le menu de gauche (LB / RB à la manette).

- Bibliothèques : une rubrique par launcher (activable, avec ses dossiers, ou ses AppId pour Windows)
  et « Autres jeux ». La pastille d'un launcher désactivé est vide.
- Application : lancement, système, apparence, mode console, raccourcis clavier, jaquettes, jeux
  masqués, journal, et « À propos » (version, fichier des paramètres).
- « Par défaut », à côté d'un réglage, remet sa valeur par défaut ; grisé, le réglage l'a déjà.
- Rien n'est appliqué avant « Enregistrer et rechercher les jeux » ; la barre du bas signale les
  modifications non enregistrées.

## Système

Dans Paramètres > Système :
- **Icône à côté de l'horloge** (activée par défaut). Clic : ouvre la fenêtre. Clic droit : ouvrir, mode
  console, quitter. Survol : nombre de jeux et dernier jeu lancé.
  - **Le bouton × garde l'appli ouverte** : la fenêtre se cache dans la zone de notification ; pour
    quitter, clic droit sur l'icône → Quitter.
  - **Le bouton — cache la fenêtre** dans la zone de notification, y compris la réduction au lancement
    d'un jeu.
- **Lancer avec Windows** : une valeur `ngblays-game-launcher` dans
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (sans droits d'administrateur), retirée quand
  l'option est désactivée. Si l'exe est déplacé, le chemin est corrigé au lancement suivant.
  - **Démarrer caché** : lancée avec Windows, l'appli reste dans la zone de notification (sans l'icône :
    réduite dans la barre des tâches).
- **Pas de mise en veille en mode console**, et en option l'écran gardé allumé : seulement tant que le mode
  console est affiché ; la fenêtre réduite pendant une partie, Windows peut de nouveau se mettre en veille.
  Les réglages d'alimentation ne sont pas modifiés.

L'appli ne s'ouvre qu'une fois, même copiée dans plusieurs dossiers : relancer `ngblays-game-launcher.exe` fait réapparaître la fenêtre
déjà ouverte, même cachée.

Les boutons « Parcourir… » ouvrent la fenêtre de choix de dossier de l'Explorateur Windows, sur le
dossier déjà indiqué s'il y en a un.

## Apparence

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
