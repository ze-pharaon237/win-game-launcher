// Package msstore gère les jeux « Windows » : jeux du Microsoft Store et de
// l'appli Xbox, ajoutés à la main par leur AppId.
package msstore

import (
	"regexp"
	"strings"

	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
)

// Jeux Windows : jeux du Microsoft Store et de l'appli Xbox, ajoutés à la main
// dans les paramètres par leur AppId (Application User Model ID), de la forme
// <paquet>_<éditeur>!<appli>, par exemple ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game.
//
// - Lancement : explorer.exe shell:AppsFolder\<AppId>, comme depuis le menu Démarrer.
// - Nom, jaquette et fiche : catalogue du Microsoft Store (displaycatalog), sans
//   compte, retrouvé par le nom de paquet (la partie avant « ! »). Gardé dans
//   details.json, comme les fiches Steam.
// - Dossier d'installation : demandé à Windows (internal/win), s'il le donne.

// appIDRe : nom de paquet (lettres, chiffres, points, tirets), « _ », identifiant
// d'éditeur (13 caractères), « ! », identifiant de l'appli dans le paquet. Rien
// d'autre ne passe : l'AppId finit sur la ligne de commande d'explorer.exe.
var appIDRe = regexp.MustCompile(`^([A-Za-z0-9.\-]{2,50}_[A-Za-z0-9]{13})!([A-Za-z0-9._\-]{1,64})$`)

func ValidAppID(id string) bool { return appIDRe.MatchString(id) }

// cleanAppID nettoie un AppId collé : espaces, guillemets, et le préfixe
// « shell:AppsFolder\ » d'un raccourci.
func cleanAppID(id string) string {
	id = strings.Trim(strings.TrimSpace(id), `"'`)
	id = strings.TrimSpace(id)
	if strings.HasPrefix(strings.ToLower(id), "shell:") {
		if i := strings.LastIndexAny(id, `\/`); i >= 0 {
			id = id[i+1:]
		}
	}
	return id
}

func CleanAppIDList(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, id := range list {
		id = cleanAppID(id)
		if id == "" || seen[strings.ToLower(id)] {
			continue
		}
		seen[strings.ToLower(id)] = true
		out = append(out, id)
	}
	return out
}

func InvalidAppIDs(list []string) []string {
	bad := []string{}
	for _, id := range list {
		if !ValidAppID(id) {
			bad = append(bad, id)
		}
	}
	return bad
}

// PackageFamily : la partie de l'AppId avant « ! » (nom de famille du paquet).
func PackageFamily(appID string) string {
	family, _, _ := strings.Cut(appID, "!")
	return family
}

// appIDName : nom provisoire tiré de l'AppId, en attendant le Store.
// « ROBLOXCorporation.RobloxGDK_…!Game » -> « Roblox GDK ».
func appIDName(appID string) string {
	pkg := PackageFamily(appID)
	if i := strings.LastIndex(pkg, "_"); i > 0 {
		pkg = pkg[:i]
	}
	last := pkg
	if i := strings.LastIndex(pkg, "."); i >= 0 {
		last = pkg[i+1:]
	}
	// « Microsoft.624F8B84B80 » : la fin n'est qu'un code, on garde le nom entier.
	if last == "" || strings.Trim(last, "0123456789ABCDEF") == "" {
		return pkg
	}
	return game.SplitCamel(last)
}

// Scan crée les jeux Windows des AppId configurés. Le nom et la jaquette
// viennent de la fiche du Store en cache (store) ; le dossier, de Windows
// (packageDirs). Un jeu dont Windows ne trouve pas le paquet reste affiché :
// il a été ajouté à la main.
func Scan(apps []string, packageDirs map[string]string, store map[string]game.StoreProduct) []game.Game {
	var games []game.Game
	for _, id := range apps {
		if !ValidAppID(id) {
			logging.Warn("windows", "", "AppId invalide, ignoré : %q", id)
			continue
		}
		family := strings.ToLower(PackageFamily(id))
		g := game.Game{
			ID:         "windows:" + strings.ToLower(id),
			Name:       appIDName(id),
			Source:     "windows",
			AppID:      id,
			InstallDir: packageDirs[family],
			LaunchURL:  `shell:AppsFolder\` + id,
		}
		if p, ok := store[family]; ok {
			g.Store = &p
			if p.Found {
				if p.Title != "" {
					g.Name = storeTitle(p.Title)
				}
				g.RemoteCover = p.Cover
				if g.RemoteCover == "" {
					g.RemoteCover = p.Hero // pas d'image verticale : l'image large, affichée en entier
				}
			}
		}
		games = append(games, g)
	}
	return games
}

// PackageDirs renvoie le dossier de chaque paquet installé, par nom de famille
// en minuscules. lookup demande à Windows le dossier d'une famille de paquets
// (vide si le paquet n'est pas installé). Un paquet introuvable est signalé dans le journal.
func PackageDirs(apps []string, lookup func(family string) (string, error)) map[string]string {
	dirs := map[string]string{}
	for _, id := range apps {
		if !ValidAppID(id) {
			continue
		}
		family := PackageFamily(id)
		key := strings.ToLower(family)
		if _, done := dirs[key]; done {
			continue
		}
		dir, err := lookup(family)
		switch {
		case err != nil:
			logging.Warn("windows", "", "%s : dossier d'installation inconnu : %v", family, err)
		case dir == "":
			logging.Warn("windows", "", "%s : Windows ne trouve pas ce paquet pour ton compte (jeu désinstallé ?)", family)
		default:
			logging.Debug("windows", dir, "%s : dossier d'installation", family)
			dirs[key] = dir
		}
	}
	return dirs
}
