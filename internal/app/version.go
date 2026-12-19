package app

// appVersion : version affichée dans « À propos ». make build la reporte aussi dans les
// propriétés de ngblays-game-launcher.exe (onglet Détails de l'Explorateur), make setup dans
// celles de l'installeur et dans son nom.
//
// Forme X.Y.Z.W, comme Windows (4 nombres ≤ 65535) : X.Y.Z la version, W le numéro de build,
// augmenté à chaque build publié.
const appVersion = "0.2.0.2"

// appName : nom affiché (titre de la fenêtre, zone de notification, messages).
const appName = "NgBlays - Game Launcher"
