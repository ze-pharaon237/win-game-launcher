package app

// appVersion : version affichée dans « À propos » et notée au démarrage dans le journal. Elle
// vient du fichier VERSION à la racine (main.go la lit à la compilation et la passe à Run).
var appVersion string

// appName : nom affiché (titre de la fenêtre, zone de notification, messages).
const appName = "NgBlays - Game Launcher"

// releaseRepo : dépôt GitHub dont les releases donnent les nouvelles versions (update_windows.go).
const releaseRepo = "ze-pharaon237/win-game-launcher"
