package main

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// Game est un jeu installé, quelle que soit sa boutique d'origine.
type Game struct {
	ID          string           `json:"id"`          // ex. "steam:570", "epic:Dill", "ubisoft:635", "windows:<appid>", "dir:d:\jeux\celeste"
	Name        string           `json:"name"`        // nom affiché (éventuellement renommé)
	DefaultName string           `json:"defaultName"` // nom détecté, avant renommage
	Source      string           `json:"source"`      // "steam", "epic", "ubisoft", "battlenet", "windows" ou "other"
	Label       string           `json:"label"`       // étiquette et onglet : nom du launcher, ou du dossier configuré pour "other"
	Cover       string           `json:"cover"`       // adresse de la jaquette en cache local ; vide tant qu'elle n'est pas téléchargée
	InstallDir  string           `json:"installDir"`
	Exe         string           `json:"exe"`             // exécutable lancé directement ; vide si lancé par une boutique
	Hidden      bool             `json:"hidden"`          // masqué par l'utilisateur
	Favorite    bool             `json:"favorite"`        // favori : affiché en tête de liste
	InstalledAt int64            `json:"installedAt"`     // date de création du dossier du jeu (secondes Unix), 0 si inconnue
	LastPlayed  int64            `json:"lastPlayed"`      // dernier lancement depuis l'appli (secondes Unix), 0 si jamais
	AppID       string           `json:"appId,omitempty"` // jeu Windows : AppId (AUMID) lancé par explorer.exe shell:AppsFolder\…
	LaunchURL   string           `json:"-"`               // steam://, com.epicgames.launcher://, uplay://, shell:AppsFolder\…
	SteamAppID  int              `json:"-"`               // jeu Steam dont on prend la jaquette (Steam, ou trouvé par son nom)
	RemoteCover string           `json:"-"`               // adresse d'origine de la jaquette (cache du catalogue Epic)
	Epic        *epicCatalogItem `json:"-"`               // textes et images du catalogue Epic, pour la fiche
	Store       *storeProduct    `json:"-"`               // jeu Windows : fiche du Microsoft Store en cache, nil si jamais demandée
}

// Direct indique que le jeu est lancé par son .exe et pas par une boutique.
func (g Game) Direct() bool { return g.LaunchURL == "" }

// storeInstall est un jeu déclaré dans le registre par Ubisoft Connect ou Battle.net.
type storeInstall struct {
	ID   string // identifiant Ubisoft (vide pour Battle.net)
	Name string
	Dir  string
}

// scanEnv contient ce que seul Windows sait fournir (registre, %ProgramData%).
type scanEnv struct {
	SteamAutoPath string                  // dossier de Steam d'après le registre
	EpicDataDir   string                  // %LOCALAPPDATA%\com.epicgames.eglv2, ou l'ancien %ProgramData%\Epic\EpicGamesLauncher\Data
	Ubisoft       []storeInstall          // HKLM\SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs
	BattleNet     []storeInstall          // programmes désinstallés par le « Blizzard Uninstaller »
	PackageDirs   map[string]string       // jeux Windows : dossier d'installation par nom de paquet (en minuscules)
	Store         map[string]storeProduct // jeux Windows : fiches du Microsoft Store en cache (details.json)
}

func (s Settings) steamRoots(env scanEnv) []string {
	root := s.Steam.Path
	if root == "" {
		root = env.SteamAutoPath
	}
	var roots []string
	if root != "" {
		roots = append(roots, root)
	}
	return append(roots, s.Steam.Libraries...)
}

func scanAll(s Settings, env scanEnv) []Game {
	var games []Game
	if s.Steam.Enabled {
		games = append(games, scanSteam(s.steamRoots(env))...)
	}
	if s.Epic.Enabled {
		dataDir := s.Epic.DataDir
		if dataDir == "" {
			dataDir = env.EpicDataDir
		}
		games = append(games, scanEpic(dataDir, s.Epic.Folders)...)
	}
	var ubiRegistry []storeInstall
	if s.Ubisoft.Enabled && s.Ubisoft.Registry {
		ubiRegistry = env.Ubisoft
		games = append(games, scanUbisoft(env.Ubisoft)...)
	}
	if s.BattleNet.Enabled && s.BattleNet.Registry {
		games = append(games, scanBattleNet(env.BattleNet)...)
	}
	if s.Windows.Enabled {
		// Avant les dossiers : un dossier de jeu Windows (C:\XboxGames\…) n'est pas un « autre jeu ».
		games = append(games, scanWindows(s.Windows.Apps, env)...)
	}

	known := map[string]bool{}
	for _, g := range games {
		if g.InstallDir != "" {
			known[pathKey(g.InstallDir)] = true
		}
	}
	if s.Ubisoft.Enabled {
		games = append(games, scanGameFolders(s.Ubisoft.Folders, "ubisoft", known, ubiRegistry)...)
	}
	if s.BattleNet.Enabled {
		games = append(games, scanGameFolders(s.BattleNet.Folders, "battlenet", known, ubiRegistry)...)
	}
	games = append(games, scanGameFolders(s.Other.Folders, "other", known, ubiRegistry)...)

	for i := range games {
		games[i].DefaultName = games[i].Name
		if games[i].Source != "other" || games[i].Label == "" {
			games[i].Label = storeLabels[games[i].Source]
		}
		o, ok := s.Overrides[games[i].ID]
		if !ok && games[i].Source == "epic" && games[i].InstallDir != "" {
			// Jeu Epic d'abord reconnu par son dossier, maintenant par son identifiant
			// (données du nouveau launcher Epic) : on garde la correction faite à l'époque.
			o = s.Overrides["dir:"+pathKey(games[i].InstallDir)]
		}
		applyOverride(&games[i], o)
		games[i].InstalledAt = dirCreated(games[i].InstallDir)
		games[i].LastPlayed = s.Played[games[i].ID]
	}
	sort.SliceStable(games, func(i, j int) bool {
		return strings.ToLower(games[i].Name) < strings.ToLower(games[j].Name)
	})

	counts := map[string]int{}
	for _, g := range games {
		counts[g.Source]++
		logDebug(g.Source, g.InstallDir, "jeu %q [%s], exe=%q, lancement par boutique=%v, steam=%d, jaquette Epic=%q",
			g.Name, g.Label, g.Exe, !g.Direct(), g.SteamAppID, g.RemoteCover)
	}
	logInfo("scan", "", "%d jeux : steam=%d epic=%d ubisoft=%d battlenet=%d windows=%d autres=%d",
		len(games), counts["steam"], counts["epic"], counts["ubisoft"], counts["battlenet"], counts["windows"], counts["other"])
	return games
}

var storeLabels = map[string]string{
	"steam": "Steam", "epic": "Epic", "ubisoft": "Ubisoft", "battlenet": "Battle.net", "windows": "Windows", "other": "Autre",
}

// folderLabel : « D:\Games\gOg » -> « gOg ».
func folderLabel(folder string) string {
	if b := filepath.Base(folder); b != "" && b != "." && b != string(filepath.Separator) && !strings.HasSuffix(b, ":") {
		return b
	}
	return folder // racine d'un disque : « D:\ »
}

func applyOverride(g *Game, o Override) {
	if o.Name != "" {
		g.Name = o.Name
	}
	if o.Exe != "" && g.Direct() {
		if p := filepath.Join(g.InstallDir, o.Exe); isFile(p) {
			g.Exe = p
		} else {
			logWarn(g.Source, p, "exécutable choisi pour %q introuvable : retour au choix automatique", g.Name)
		}
	}
	g.Hidden = o.Hidden
	g.Favorite = o.Favorite
}

func scanUbisoft(installs []storeInstall) []Game {
	var games []Game
	for _, in := range installs {
		if !isDir(in.Dir) {
			logWarn("ubisoft", in.Dir, "jeu %s déclaré dans le registre, mais dossier introuvable (déplacé ?)", in.ID)
			continue
		}
		name := in.Name
		if name == "" {
			name = folderGameName(filepath.Base(in.Dir))
		}
		games = append(games, Game{
			ID:         "ubisoft:" + in.ID,
			Name:       name,
			Source:     "ubisoft",
			InstallDir: in.Dir,
			LaunchURL:  "uplay://launch/" + in.ID + "/0",
		})
	}
	return games
}

func scanBattleNet(installs []storeInstall) []Game {
	var games []Game
	for _, in := range installs {
		if !isDir(in.Dir) {
			logWarn("battlenet", in.Dir, "%s déclaré dans le registre, mais dossier introuvable (déplacé ?)", in.Name)
			continue
		}
		if g, ok := gameFromDir(in.Dir, in.Name, "battlenet", nil); ok {
			games = append(games, g)
		}
	}
	return games
}

// Noms de dossiers qui regroupent plusieurs jeux (Ubisoft Game Launcher\games, ...).
var containerNames = map[string]bool{"games": true, "jeux": true, "game library": true}

// isContainer : le dossier regroupe des jeux au lieu d'en être un. On reste
// prudent : un jeu sans exe à sa racine (Far Cry 6\bin\FarCry6.exe) reste un jeu.
func isContainer(dir string, known map[string]bool) bool {
	if containerNames[strings.ToLower(filepath.Base(dir))] {
		return true
	}
	prefix := pathKey(dir) + string(filepath.Separator)
	for k := range known {
		if strings.HasPrefix(k, prefix) {
			return true // contient un jeu déjà trouvé : D:\SteamLibrary, ...
		}
	}
	// Des sous-dossiers marqués par une boutique sont des jeux.
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() || skipDir(e.Name()) {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		if isFile(filepath.Join(sub, ".build.info")) || isDir(filepath.Join(sub, ".egstore")) {
			return true
		}
	}
	return false
}

// scanGameFolders parcourt des dossiers de jeux. Chaque sous-dossier est un jeu,
// sauf les launchers (ignorés) et les dossiers qui regroupent des jeux
// (parcourus à leur tour, jusqu'à 3 niveaux).
func scanGameFolders(folders []string, source string, known map[string]bool, ubiRegistry []storeInstall) []Game {
	ubiByName := map[string]storeInstall{}
	for _, in := range ubiRegistry {
		ubiByName[strings.ToLower(filepath.Base(in.Dir))] = in
	}

	var games []Game
	label := "" // nom du dossier configuré en cours, étiquette des jeux "other"
	var visit func(dir string, depth int)
	visit = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			logWarn(source, dir, "dossier illisible : %v", err)
			return
		}
		for _, e := range entries {
			if !e.IsDir() || skipDir(e.Name()) {
				continue
			}
			sub := filepath.Join(dir, e.Name())
			key := pathKey(sub)
			if known[key] {
				continue
			}
			if l := launcherOf(sub); l != "" {
				logInfo(source, sub, "launcher %s ignoré", l)
				continue
			}
			if depth < 3 && isContainer(sub, known) {
				logDebug(source, sub, "dossier qui regroupe des jeux : parcouru")
				visit(sub, depth+1)
				continue
			}
			if g, ok := gameFromDir(sub, "", source, ubiByName); ok {
				known[key] = true
				g.Label = label
				games = append(games, g)
			}
		}
	}

	for _, folder := range folders {
		if !isDir(folder) {
			logWarn(source, folder, "dossier introuvable")
			continue
		}
		label = folderLabel(folder)
		if l := launcherOf(folder); l != "" {
			// Ubisoft range ses jeux dans un sous-dossier « games » de son launcher.
			if g := filepath.Join(folder, "games"); isDir(g) {
				logInfo(source, folder, "dossier du launcher %s : seul son sous-dossier games est parcouru", l)
				visit(g, 1)
			} else {
				logWarn(source, folder, "dossier du launcher %s : il ne contient pas de jeux", l)
			}
			continue
		}
		visit(folder, 0)
	}
	return games
}

// gameFromDir crée le jeu d'un dossier. name vide = nom déduit du dossier.
// Un fichier .build.info indique un jeu Battle.net, quel que soit le dossier configuré.
func gameFromDir(dir, name, source string, ubiByName map[string]storeInstall) (Game, bool) {
	if name == "" {
		name = folderGameName(filepath.Base(dir))
	}
	if isFile(filepath.Join(dir, ".build.info")) {
		source = "battlenet"
	}
	if source != "battlenet" {
		if in, ok := ubiByName[strings.ToLower(filepath.Base(dir))]; ok {
			// Jeu Ubisoft déplacé : Ubisoft Connect ne le connaît plus ici, on garde
			// son nom mais on le lance directement.
			source = "ubisoft"
			if in.Name != "" {
				name = in.Name
			}
		}
	}
	cands := findExeCandidates(dir, name, source == "battlenet")
	if len(cands) == 0 {
		logWarn(source, dir, "%s : aucun exécutable de jeu trouvé", name)
		return Game{}, false
	}
	return Game{
		ID:         "dir:" + pathKey(dir),
		Name:       name,
		Source:     source,
		InstallDir: dir,
		Exe:        filepath.Join(dir, cands[0].Rel),
	}, true
}

// folderGameName : "Hollow_Knight" -> "Hollow Knight", "WorldWarZ" -> "World War Z".
// Les noms collés ne sont découpés que s'ils ne contiennent aucun séparateur.
func folderGameName(folder string) string {
	name := strings.Join(strings.Fields(strings.ReplaceAll(folder, "_", " ")), " ")
	if strings.ContainsAny(name, " -.") {
		return name
	}
	return splitCamel(name)
}

// splitCamel coupe entre une minuscule et une majuscule, et entre une lettre et un chiffre.
func splitCamel(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if i > 0 {
			prev := rs[i-1]
			if (unicode.IsLower(prev) && unicode.IsUpper(r)) || (unicode.IsLetter(prev) && unicode.IsDigit(r)) {
				b.WriteRune(' ')
			}
		}
		b.WriteRune(r)
	}
	return b.String()
}
