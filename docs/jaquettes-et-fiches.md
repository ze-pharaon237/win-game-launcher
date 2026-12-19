# Jaquettes et fiches des jeux

[← Sommaire](../README.md)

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
