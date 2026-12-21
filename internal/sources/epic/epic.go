// Package epic trouve les jeux Epic Games : données du launcher Epic (nouveau
// ou ancien format) et dossiers de jeux contenant .egstore.
package epic

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/sources/folders"
)

// Les jeux Epic sont trouvés de deux façons :
//
//  1. Les données du launcher Epic : il connaît le jeu et sait où il est. On le
//     lance via le launcher Epic. Deux formats existent :
//     - nouveau launcher (octobre 2026, com.epicgames.eglv2) : %LOCALAPPDATA%\com.epicgames.eglv2,
//     avec installations.jsonl (jeux installés) et cache\prod\catalog-cache.json (titres, jaquettes) ;
//     - ancien launcher : %ProgramData%\Epic\EpicGamesLauncher\Data, avec Manifests\*.item
//     et Catalog\catcache.bin.
//  2. Les dossiers configurés : chaque jeu Epic contient un dossier .egstore. Son
//     identifiant vient de .egstore\*.mancpn (ancien launcher) ou, à défaut, des données
//     du launcher (même dossier, ou .egstore\<installation>.manifest). Si le launcher ne
//     connaît pas le jeu à cet emplacement (jeu déplacé à la main), on lance directement son .exe.

// Formats du dossier de données du launcher Epic.
const (
	epicFormatNone   = ""
	epicFormatNew    = "eglv2"  // nouveau launcher (com.epicgames.eglv2)
	epicFormatLegacy = "legacy" // ancien launcher (EpicGamesLauncher\Data)
)

// epicDataFormat reconnaît le format d'un dossier de données du launcher Epic.
func epicDataFormat(dir string) string {
	switch {
	case dir == "" || !files.IsDir(dir):
		return epicFormatNone
	case files.IsFile(filepath.Join(dir, "installations.jsonl")),
		files.IsFile(filepath.Join(dir, "last-version.txt")),
		files.IsDir(filepath.Join(dir, "cache", "prod")),
		strings.EqualFold(files.AnyBase(dir), "com.epicgames.eglv2"):
		return epicFormatNew
	case files.IsDir(filepath.Join(dir, "Manifests")),
		files.IsFile(filepath.Join(dir, "Catalog", "catcache.bin")):
		return epicFormatLegacy
	}
	return epicFormatNone
}

// epicManifest : un jeu installé connu du launcher. Lu tel quel dans un fichier
// .item de l'ancien launcher, ou converti depuis installations.jsonl.
type epicManifest struct {
	DisplayName         string   `json:"DisplayName"`
	AppName             string   `json:"AppName"`
	MainGameAppName     string   `json:"MainGameAppName"`
	CatalogNamespace    string   `json:"CatalogNamespace"`
	CatalogItemID       string   `json:"CatalogItemId"`
	InstallLocation     string   `json:"InstallLocation"`
	LaunchExecutable    string   `json:"LaunchExecutable"`
	InstallationGUID    string   `json:"InstallationGuid"` // nom du fichier .egstore\<guid>.manifest
	AppCategories       []string `json:"AppCategories"`
	IsIncompleteInstall bool     `json:"bIsIncompleteInstall"`
}

// parseEpicManifest lit un fichier .item. ok vaut false pour un DLC,
// une installation pas terminée ou ce qui n'est pas un jeu (moteur Unreal...).
func parseEpicManifest(data []byte) (m epicManifest, ok bool, err error) {
	if err = json.Unmarshal(files.TrimBOM(data), &m); err != nil {
		return m, false, err
	}
	if m.AppName == "" || m.DisplayName == "" || m.IsIncompleteInstall {
		return m, false, nil
	}
	if m.MainGameAppName != "" && m.MainGameAppName != m.AppName {
		return m, false, nil // DLC installé à part
	}
	if len(m.AppCategories) > 0 {
		isGame := false
		for _, c := range m.AppCategories {
			if c == "games" {
				isGame = true
				break
			}
		}
		if !isGame {
			return m, false, nil
		}
	}
	return m, true, nil
}

// epicInstallation : une ligne de installations.jsonl (nouveau launcher).
type epicInstallation struct {
	InstallationID       string `json:"installationId"`
	ParentInstallationID string `json:"parentInstallationId"` // DLC ou composant d'un autre jeu
	Complete             bool   `json:"complete"`
	Dir                  string `json:"dir"`
	Namespace            string `json:"namespace"`
	ItemID               string `json:"itemId"`
	ArtifactID           string `json:"artifactId"` // l'AppName de l'ancien launcher
	LaunchExecutable     string `json:"launchExecutable"`

	everComplete bool // une ligne complete:true a déjà été écrite pour cette installation
}

// parseEpicInstallations lit installations.jsonl. Le fichier ne fait que grandir :
// chaque changement ajoute une ligne (complete:false au début d'une installation ou
// d'une mise à jour, complete:true à la fin). On fusionne donc les lignes de chaque
// installationId, dans l'ordre, pour obtenir son état actuel. La première ligne est
// un en-tête sans installationId. bad compte les lignes illisibles.
func parseEpicInstallations(data []byte) (list []epicInstallation, bad int) {
	byID := map[string]*epicInstallation{}
	var order []string
	for _, line := range bytes.Split(files.TrimBOM(data), []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var in epicInstallation
		if json.Unmarshal(line, &in) != nil {
			bad++
			continue
		}
		if in.InstallationID == "" {
			continue // en-tête
		}
		cur, ok := byID[in.InstallationID]
		if !ok {
			cur = &epicInstallation{InstallationID: in.InstallationID}
			byID[in.InstallationID] = cur
			order = append(order, in.InstallationID)
		}
		for _, f := range []struct {
			dst *string
			src string
		}{
			{&cur.ParentInstallationID, in.ParentInstallationID},
			{&cur.Dir, in.Dir},
			{&cur.Namespace, in.Namespace},
			{&cur.ItemID, in.ItemID},
			{&cur.ArtifactID, in.ArtifactID},
			{&cur.LaunchExecutable, in.LaunchExecutable},
		} {
			if f.src != "" {
				*f.dst = f.src
			}
		}
		cur.Complete = in.Complete
		cur.everComplete = cur.everComplete || in.Complete
	}
	for _, id := range order {
		list = append(list, *byID[id])
	}
	return list, bad
}

// epicInstallationGame convertit une installation du nouveau launcher. ok vaut
// false pour un DLC, ou une installation jamais terminée dont l'exe est absent.
// Une installation en cours de mise à jour (complete:false après un complete:true)
// reste un jeu installé.
func epicInstallationGame(in epicInstallation, catalog map[string]game.EpicCatalogItem) (epicManifest, bool) {
	if in.ArtifactID == "" || in.Dir == "" || in.ParentInstallationID != "" {
		return epicManifest{}, false
	}
	if !in.everComplete && (in.LaunchExecutable == "" || !files.IsFile(filepath.Join(in.Dir, in.LaunchExecutable))) {
		return epicManifest{}, false
	}
	name := catalog[in.ItemID].Title
	if name == "" {
		name = game.NameFromFolder(files.AnyBase(in.Dir))
	}
	return epicManifest{
		DisplayName:      name,
		AppName:          in.ArtifactID,
		CatalogNamespace: in.Namespace,
		CatalogItemID:    in.ItemID,
		InstallLocation:  in.Dir,
		LaunchExecutable: in.LaunchExecutable,
		InstallationGUID: in.InstallationID,
	}, true
}

// epicMancpn : fichier .egstore\<id>.mancpn présent dans chaque jeu installé par l'ancien launcher.
type epicMancpn struct {
	AppName          string `json:"AppName"`
	CatalogNamespace string `json:"CatalogNamespace"`
	CatalogItemID    string `json:"CatalogItemId"`
}

func readMancpn(gameDir string) (epicMancpn, bool) {
	for _, f := range files.List(filepath.Join(gameDir, ".egstore"), "", ".mancpn") {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var m epicMancpn
		if json.Unmarshal(files.TrimBOM(data), &m) == nil && m.AppName != "" {
			return m, true
		}
	}
	return epicMancpn{}, false
}

// egstoreInstallIDs renvoie les noms (en minuscules, sans extension) des fichiers
// .egstore\*.manifest d'un jeu : l'identifiant de son installation.
func egstoreInstallIDs(gameDir string) []string {
	var ids []string
	for _, f := range files.List(filepath.Join(gameDir, ".egstore"), "", ".manifest") {
		ids = append(ids, strings.ToLower(strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))))
	}
	return ids
}

// epicCatalogJSON : un produit du catalogue, dans les deux formats.
type epicCatalogJSON struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Developer   string `json:"developer"`
	KeyImages   []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	} `json:"keyImages"`
}

// entry renvoie le titre et la meilleure jaquette disponible.
func (it epicCatalogJSON) entry() game.EpicCatalogItem {
	preference := []string{"DieselGameBoxTall", "OfferImageTall", "DieselGameBox", "Thumbnail"}
	byType := map[string]string{}
	for _, img := range it.KeyImages {
		byType[img.Type] = img.URL
	}
	first := func(types ...string) string {
		for _, t := range types {
			if u := byType[t]; u != "" {
				return u
			}
		}
		return ""
	}
	entry := game.EpicCatalogItem{Title: it.Title, Description: it.Description, Developer: it.Developer}
	entry.Cover = first(preference...)
	entry.Hero = first("DieselGameBox", "OfferImageWide", "DieselStoreFrontWide", "Featured")
	entry.Logo = first("DieselGameBoxLogo")
	if entry.Description == it.Title {
		entry.Description = "" // certains produits n'ont que leur titre comme description
	}
	return entry
}

// parseEpicCatalog lit catcache.bin (ancien launcher : JSON encodé en base64) et
// renvoie, pour chaque CatalogItemId, le titre et la meilleure jaquette disponible.
func parseEpicCatalog(data []byte) map[string]game.EpicCatalogItem {
	raw := strings.TrimSpace(string(data))
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		if decoded, err = base64.RawStdEncoding.DecodeString(raw); err != nil {
			return nil
		}
	}
	var items []epicCatalogJSON
	if json.Unmarshal(decoded, &items) != nil {
		return nil
	}
	catalog := make(map[string]game.EpicCatalogItem, len(items))
	for _, it := range items {
		catalog[it.ID] = it.entry()
	}
	return catalog
}

// parseEpicCatalogCache lit cache\prod\catalog-cache.json (nouveau launcher) :
// { "items": { "<itemId>": { "item": { "title": ..., "keyImages": [...] } } } }.
// Un produit rangé sans l'enveloppe « item » est accepté aussi.
func parseEpicCatalogCache(data []byte) map[string]game.EpicCatalogItem {
	var doc struct {
		Items map[string]json.RawMessage `json:"items"`
	}
	if json.Unmarshal(files.TrimBOM(data), &doc) != nil || doc.Items == nil {
		return nil
	}
	catalog := make(map[string]game.EpicCatalogItem, len(doc.Items))
	for id, raw := range doc.Items {
		var wrapped struct {
			Item *epicCatalogJSON `json:"item"`
		}
		var it epicCatalogJSON
		if json.Unmarshal(raw, &wrapped) == nil && wrapped.Item != nil {
			it = *wrapped.Item
		} else if json.Unmarshal(raw, &it) != nil {
			continue
		}
		if id == "" {
			id = it.ID
		}
		catalog[id] = it.entry()
	}
	return catalog
}

// epicLaunchURL : lancement par le launcher Epic. L'ancien launcher utilise des
// « : » encodés (comme ses raccourcis), le nouveau a été vérifié avec des « : » tels quels.
func epicLaunchURL(namespace, itemID, appName string, newLauncher bool) string {
	sep := "%3A"
	if newLauncher {
		sep = ":"
	}
	return "com.epicgames.launcher://apps/" +
		namespace + sep + itemID + sep + appName + "?action=launch&silent=true"
}

// findEpicInstalls cherche les dossiers contenant .egstore, jusqu'à 3 niveaux
// sous chaque dossier configuré : « D:\Epic Games » comme « D:\Epic Games\Games » marchent.
// L'identifiant est vide si .egstore ne contient pas de .mancpn lisible.
func findEpicInstalls(dirs []string) map[string]epicMancpn {
	found := map[string]epicMancpn{} // dossier du jeu -> identifiant
	var visit func(dir string, depth int)
	visit = func(dir string, depth int) {
		if files.IsDir(filepath.Join(dir, ".egstore")) {
			m, _ := readMancpn(dir)
			found[dir] = m
			return
		}
		if depth == 3 {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			logging.Warn("epic", dir, "dossier illisible : %v", err)
			return
		}
		for _, e := range entries {
			if e.IsDir() && !folders.SkipDir(e.Name()) {
				visit(filepath.Join(dir, e.Name()), depth+1)
			}
		}
	}
	for _, f := range dirs {
		if !files.IsDir(f) {
			logging.Warn("epic", f, "dossier introuvable")
			continue
		}
		visit(f, 0)
	}
	return found
}

// readEpicLauncherData lit les jeux installés (par AppName) et le catalogue du
// launcher Epic, dans le format du dossier donné.
func readEpicLauncherData(dataDir string) (format string, manifests map[string]epicManifest, catalog map[string]game.EpicCatalogItem) {
	manifests = map[string]epicManifest{}
	format = epicDataFormat(dataDir)
	switch format {
	case epicFormatNone:
		logging.Warn("epic", dataDir, "données du launcher Epic introuvables : pas de lancement par Epic ni de jaquettes Epic. "+
			"Si le launcher Epic est installé, indique son dossier de données dans les paramètres "+
			`(nouveau launcher : %%LOCALAPPDATA%%\com.epicgames.eglv2 ; ancien : celui qui contient Manifests)`)
		return format, manifests, nil

	case epicFormatNew:
		catPath := filepath.Join(dataDir, "cache", "prod", "catalog-cache.json")
		if !files.IsFile(catPath) {
			if m, _ := filepath.Glob(filepath.Join(dataDir, "cache", "*", "catalog-cache.json")); len(m) > 0 {
				catPath = m[0]
			}
		}
		if data, err := os.ReadFile(catPath); err != nil {
			logging.Warn("epic", catPath, "cache du catalogue absent : pas de jaquettes Epic (il est créé quand le launcher Epic affiche ta bibliothèque)")
		} else if catalog = parseEpicCatalogCache(data); catalog == nil {
			logging.Warn("epic", catPath, "cache du catalogue illisible (format inconnu) : pas de jaquettes Epic")
		} else {
			logging.Info("epic", catPath, "cache du catalogue lu : %d produits", len(catalog))
		}
		instPath := filepath.Join(dataDir, "installations.jsonl")
		data, err := os.ReadFile(instPath)
		if err != nil {
			logging.Warn("epic", instPath, "liste des jeux installés du launcher Epic absente : pas de lancement par Epic (%v)", err)
			return format, manifests, catalog
		}
		list, bad := parseEpicInstallations(data)
		if bad > 0 {
			logging.Warn("epic", instPath, "%d lignes illisibles ignorées", bad)
		}
		for _, in := range list {
			m, ok := epicInstallationGame(in, catalog)
			if !ok {
				logging.Debug("epic", in.Dir, "installation %s ignorée (DLC, ou installation pas terminée)", in.InstallationID)
				continue
			}
			manifests[m.AppName] = m
		}
		logging.Info("epic", instPath, "nouveau launcher Epic : %d jeux installés", len(manifests))

	case epicFormatLegacy:
		catPath := filepath.Join(dataDir, "Catalog", "catcache.bin")
		if data, err := os.ReadFile(catPath); err != nil {
			logging.Warn("epic", catPath, "cache du catalogue absent : pas de jaquettes Epic (il est créé quand le launcher Epic affiche ta bibliothèque)")
		} else if catalog = parseEpicCatalog(data); catalog == nil {
			logging.Warn("epic", catPath, "cache du catalogue illisible (format inconnu) : pas de jaquettes Epic")
		} else {
			logging.Info("epic", catPath, "cache du catalogue lu : %d produits", len(catalog))
		}
		for _, f := range files.List(filepath.Join(dataDir, "Manifests"), "", ".item") {
			data, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			m, ok, err := parseEpicManifest(data)
			if err != nil {
				logging.Warn("epic", f, "manifeste illisible : %v", err)
				continue
			}
			if ok {
				manifests[m.AppName] = m
			}
		}
		logging.Info("epic", dataDir, "ancien launcher Epic : %d jeux installés", len(manifests))
	}
	return format, manifests, catalog
}

// IsDataDir indique si dir est un dossier de données du launcher Epic (nouveau ou ancien format).
func IsDataDir(dir string) bool { return epicDataFormat(dir) != epicFormatNone }

// WatchTarget : où le launcher Epic note ses installations, pour les surveiller. Nouveau
// launcher : installations.jsonl dans son dossier de données ; ancien : un fichier .item par jeu
// dans Manifests. ok vaut false si dataDir n'est pas un dossier de données Epic.
func WatchTarget(dataDir string) (dir string, match func(name string) bool, ok bool) {
	switch epicDataFormat(dataDir) {
	case epicFormatNew:
		return dataDir, func(n string) bool { return strings.EqualFold(n, "installations.jsonl") }, true
	case epicFormatLegacy:
		return filepath.Join(dataDir, "Manifests"), func(n string) bool { return strings.HasSuffix(strings.ToLower(n), ".item") }, true
	}
	return "", nil, false
}

// Scan trouve les jeux Epic : ceux des données du launcher (dataDir), puis ceux
// des dossiers configurés (dirs) que le launcher ne connaît pas à cet endroit.
func Scan(dataDir string, dirs []string) []game.Game {
	format, manifests, catalog := readEpicLauncherData(dataDir)

	// Pour retrouver un jeu des dossiers configurés dans les données du launcher.
	byPath := map[string]epicManifest{}
	byInstall := map[string]epicManifest{}
	for _, m := range manifests {
		byPath[files.PathKey(m.InstallLocation)] = m
		if m.InstallationGUID != "" {
			byInstall[strings.ToLower(m.InstallationGUID)] = m
		}
	}

	byApp := map[string]game.Game{} // par AppName, ou par dossier si l'identifiant est inconnu
	cover := func(itemID, name string) string {
		c := catalog[itemID].Cover
		if c == "" && catalog != nil && itemID != "" {
			logging.Debug("epic", "", "pas de jaquette pour %s dans le cache du catalogue", name)
		}
		return c
	}

	// 1. Jeux connus du launcher, à l'emplacement où il les attend.
	for _, m := range manifests {
		if !files.IsDir(m.InstallLocation) {
			continue // déplacé ou supprimé : peut-être retrouvé à l'étape 2
		}
		byApp[m.AppName] = game.Game{
			ID:          "epic:" + m.AppName,
			Name:        m.DisplayName,
			Source:      "epic",
			RemoteCover: cover(m.CatalogItemID, m.DisplayName),
			Epic:        catalogInfo(catalog, m.CatalogItemID),
			InstallDir:  m.InstallLocation,
			LaunchURL:   epicLaunchURL(m.CatalogNamespace, m.CatalogItemID, m.AppName, format == epicFormatNew),
		}
	}

	// 2. Jeux trouvés dans les dossiers configurés, que le launcher ne connaît pas à cet endroit.
	for dir, id := range findEpicInstalls(dirs) {
		if id.AppName == "" {
			// .egstore sans .mancpn (toujours le cas avec le nouveau launcher) : on retrouve
			// le jeu dans les données du launcher par son dossier, par l'identifiant de son
			// installation (.egstore\<id>.manifest), puis par le nom de son dossier (ancien emplacement).
			m, found := byPath[files.PathKey(dir)]
			if !found {
				for _, iid := range egstoreInstallIDs(dir) {
					if m, found = byInstall[iid]; found {
						break
					}
				}
			}
			if !found {
				for _, cand := range manifests {
					if strings.EqualFold(files.AnyBase(cand.InstallLocation), filepath.Base(dir)) {
						m, found = cand, true
						break
					}
				}
			}
			if found {
				id = epicMancpn{AppName: m.AppName, CatalogNamespace: m.CatalogNamespace, CatalogItemID: m.CatalogItemID}
			} else {
				logging.Warn("epic", dir, "identifiant Epic introuvable (ni .mancpn, ni jeu du launcher Epic à cet endroit) : jeu reconnu par son dossier")
			}
		}
		key := id.AppName
		if key == "" {
			key = "dir:" + files.PathKey(dir)
		}
		if g, ok := byApp[key]; ok {
			if files.PathKey(g.InstallDir) != files.PathKey(dir) {
				logging.Warn("epic", dir, "%s est aussi installé dans %s : cette copie est ignorée", g.Name, g.InstallDir)
			}
			continue
		}
		m := manifests[id.AppName] // peut être vide, ou pointer vers l'ancien emplacement
		name := m.DisplayName
		if name == "" {
			name = catalog[id.CatalogItemID].Title
		}
		if name == "" {
			name = game.NameFromFolder(filepath.Base(dir))
		}
		exe := ""
		if m.LaunchExecutable != "" && files.IsFile(filepath.Join(dir, m.LaunchExecutable)) {
			exe = filepath.Join(dir, m.LaunchExecutable)
		} else if c := folders.FindExeCandidates(dir, name, false); len(c) > 0 {
			exe = filepath.Join(dir, c[0].Rel)
		}
		if exe == "" {
			logging.Warn("epic", dir, "%s : aucun exécutable de jeu trouvé", name)
			continue
		}
		gameID := "epic:" + id.AppName
		if id.AppName == "" {
			gameID = key
		}
		byApp[key] = game.Game{
			ID:          gameID,
			Name:        name,
			Source:      "epic",
			RemoteCover: cover(id.CatalogItemID, name),
			Epic:        catalogInfo(catalog, id.CatalogItemID),
			InstallDir:  dir,
			Exe:         exe,
		}
	}

	games := make([]game.Game, 0, len(byApp))
	for _, g := range byApp {
		games = append(games, g)
	}
	logging.Info("epic", "", "%d jeux Epic trouvés (%d connus du launcher)", len(games), len(manifests))
	return games
}

// catalogInfo : ce que le catalogue Epic sait d'un produit, pour la fiche du jeu.
func catalogInfo(catalog map[string]game.EpicCatalogItem, itemID string) *game.EpicCatalogItem {
	if it, ok := catalog[itemID]; ok && itemID != "" {
		return &it
	}
	return nil
}
