// Package win regroupe tous les appels à Windows : fenêtre sans barre de titre,
// plein écran, raccourci global, bouton Xbox de la manette (XInput), icône de
// la zone de notification, instance unique, démarrage avec Windows, anti-veille,
// choix de dossier, ouverture de fichiers et de programmes, registre
// (emplacement des launchers), paquets du Microsoft Store, date de création d'un
// dossier.
//
// Il ne connaît pas l'appli : il donne des fonctions et des types simples, et
// signale les événements de la fenêtre par des fonctions (FrameEvents). C'est
// internal/app qui décide quoi en faire.
//
// Hors Windows, seul DirCreated existe (pour les tests sous Linux).
package win
