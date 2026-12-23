# Paramètres

[← Sommaire](../README.md)

**⚙ Paramètres** : une rubrique par page, choisie dans le menu de gauche (LB / RB à la manette).

- Bibliothèques : une rubrique par launcher (activable, avec ses dossiers, ou ses AppId pour Windows)
  et « Autres jeux ». La pastille d'un launcher désactivé est vide.
- Application : lancement, système, apparence, mode console, raccourcis (clavier et [bouton Xbox](utilisation.md#bouton-xbox)), jaquettes, jeux
  masqués, journal, et « À propos » (version, fichier des paramètres, [mises à jour](#mises-à-jour)).
- « Par défaut », à côté d'un réglage, remet sa valeur par défaut ; grisé, le réglage l'a déjà.
- Rien n'est appliqué avant « Enregistrer et rechercher les jeux » ; la barre du bas signale les
  modifications non enregistrées.

## Système

Dans Paramètres > Système :
- **Icône à côté de l'horloge** (activée par défaut). Clic : ouvre la fenêtre. Clic droit : ouvrir, mode
  console, quitter (et la nouvelle version quand il y en a une). Survol : nombre de jeux, dernier jeu
  lancé et nouvelle version disponible (« prête à installer » une fois téléchargée).
  - **Le bouton × garde l'appli ouverte** : la fenêtre se cache dans la zone de notification ; pour
    quitter, clic droit sur l'icône → Quitter.
  - **Le bouton — cache la fenêtre** dans la zone de notification, y compris la réduction au lancement
    d'un jeu.
- **Ajouter tout seuls les jeux installés** (activé par défaut) : les dossiers de jeux et les launchers
  sont surveillés, et un jeu installé ou copié apparaît sans relancer la recherche à la main (voir
  [Nouveaux jeux détectés tout seuls](detection-des-jeux.md#nouveaux-jeux-détectés-tout-seuls)).
- **Lancer avec Windows** : une valeur `ngblays-game-launcher` dans
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` (sans droits d'administrateur), retirée quand
  l'option est désactivée. Si l'exe est déplacé, le chemin est corrigé au lancement suivant.
  - **Démarrer caché** : lancée avec Windows, l'appli reste dans la zone de notification (sans l'icône :
    réduite dans la barre des tâches).
- **Pas de mise en veille en mode console**, et en option l'écran gardé allumé : seulement tant que le mode
  console est affiché ; la fenêtre réduite pendant une partie, Windows peut de nouveau se mettre en veille.
  Les réglages d'alimentation ne sont pas modifiés.

L'appli ne s'ouvre qu'une fois par dossier : relancer `ngblays-game-launcher.exe` fait réapparaître la fenêtre
déjà ouverte, même cachée.

Les boutons « Parcourir… » ouvrent la fenêtre de choix de dossier de l'Explorateur Windows, sur le
dossier déjà indiqué s'il y en a un.

## Mises à jour

Dans Paramètres > À propos, l'appli demande à GitHub la dernière version publiée (releases du dépôt, API
publique : ni compte ni donnée envoyée). Une version plus récente est signalée :

- par un bouton à côté de « ⚙ Paramètres » (pas en mode console) : une flèche quand elle est disponible
  (clic : ouvre À propos), une pastille pleine quand elle est téléchargée (clic : l'installe) ;
- par une pastille sur « À propos » ;
- au survol de l'icône de notification, et dans son menu (« Nouvelle version… », ou « Installer la
  version … » une fois téléchargée).

Réglages :

- **Vérifier maintenant**, à tout moment.
- **Vérifier automatiquement** (activé par défaut) : toujours au démarrage (3 secondes après), quel que
  soit l'intervalle, puis selon l'**intervalle** tant que l'appli reste ouverte, même cachée : toutes les
  heures, toutes les 6 heures, une fois par jour (par défaut), ou jamais (« à chaque démarrage
  seulement »). Après un échec (pas de réseau…), pas de nouvel essai avant une heure. Activée dans les
  paramètres alors que l'appli tourne, elle vérifie dans les 5 minutes.
- **Quand une nouvelle version est trouvée** :
  - **me prévenir seulement** (par défaut) : « Voir les nouveautés » ouvre la page de la release,
    « Installer » la télécharge et l'installe ;
  - **la télécharger, prête à installer** : elle est téléchargée tout de suite, et le bouton à côté de
    « Paramètres » le signale.

Rien n'est jamais installé sans un clic de ta part (« Installer », le bouton de l'en-tête ou le menu de
l'icône de notification).

Le fichier est téléchargé dans `updates\` et vérifié avec l'empreinte SHA-256 de `SHA256SUMS.txt`, publié
avec la release ; s'il ne correspond pas, rien n'est gardé. Il reste d'un démarrage à l'autre : à la
vérification suivante, il est seulement revérifié (pas de nouveau téléchargement) et signalé comme prêt,
même avec « me prévenir seulement ». Il est retiré une fois sa version installée, ou quand une version
plus récente est téléchargée.

- **Appli installée** (avec le setup : `uninstall.exe` à côté de l'exe) : le setup de la release est lancé
  sans fenêtre (`/S /UPDATE`, voir [Installer](installer.md#mise-à-jour-depuis-lappli)), l'appli se ferme
  et revient d'elle-même, réglages gardés.
- **Exe portable** : le nouvel exe portable prend la place de celui-ci (l'ancien est renommé
  `ngblays-game-launcher.exe.old`, supprimé au démarrage suivant), puis l'appli redémarre.

Dans les deux cas, l'appli revient cachée si sa fenêtre l'était, et affiche « Mise à jour installée »
sinon.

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
