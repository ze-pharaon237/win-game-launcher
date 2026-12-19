package win

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"gamelauncher/internal/files"
)

// Ce que le registre dit des launchers : emplacement de Steam et des données du
// launcher Epic, jeux installés par Ubisoft Connect et Battle.net.

// Install est un jeu déclaré dans le registre par Ubisoft Connect ou Battle.net.
type Install struct {
	ID   string // identifiant Ubisoft (vide pour Battle.net)
	Name string
	Dir  string
}

func readRegString(root registry.Key, path, name string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return v
}

// SteamPath renvoie le dossier de Steam, vide s'il est introuvable.
func SteamPath() string {
	if p := readRegString(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"); p != "" {
		return filepath.Clean(p) // SteamPath utilise des « / »
	}
	if p := readRegString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"); p != "" {
		return p
	}
	if p := `C:\Program Files (x86)\Steam`; files.IsDir(p) {
		return p
	}
	return ""
}

// EpicDataDir renvoie le dossier de données du launcher Epic installé : le premier
// candidat que valid reconnaît (epic.IsDataDir), sinon le dossier par défaut. Le nouveau
// launcher (octobre 2026) range tout dans %LOCALAPPDATA%\com.epicgames.eglv2 et
// l'indique dans HKCU ; l'ancien dans %ProgramData%\Epic\EpicGamesLauncher\Data.
// Le nouveau passe en premier : après une migration, l'ancien dossier peut rester.
func EpicDataDir(valid func(dir string) bool) string {
	const epicKey = `Software\Epic Games\EpicGamesLauncher`
	newDir := ""
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		newDir = filepath.Join(local, "com.epicgames.eglv2")
	}
	programData := os.Getenv("ProgramData")
	if programData == "" {
		programData = `C:\ProgramData`
	}
	legacyDir := filepath.Join(programData, "Epic", "EpicGamesLauncher", "Data")

	candidates := []string{
		readRegString(registry.CURRENT_USER, epicKey, "AppDataPath"),
		newDir,
		readRegString(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\`+epicKey, "AppDataPath"),
		legacyDir,
	}
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if c = filepath.Clean(c); valid(c) {
			return c
		}
	}
	if newDir != "" {
		return newDir
	}
	return legacyDir
}

func subKeys(root registry.Key, path string) []string {
	k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.WOW64_64KEY)
	if err != nil {
		return nil
	}
	defer k.Close()
	names, _ := k.ReadSubKeyNames(-1)
	return names
}

const (
	uninstall32 = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`
	uninstall64 = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
)

// UbisoftInstalls lit les jeux installés par Ubisoft Connect.
func UbisoftInstalls() []Install {
	const installs = `SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs`
	var out []Install
	for _, id := range subKeys(registry.LOCAL_MACHINE, installs) {
		dir := readRegString(registry.LOCAL_MACHINE, installs+`\`+id, "InstallDir")
		if dir == "" {
			continue
		}
		name := readRegString(registry.LOCAL_MACHINE, uninstall32+`\Uplay Install `+id, "DisplayName")
		if name == "" {
			name = readRegString(registry.LOCAL_MACHINE, uninstall64+`\Uplay Install `+id, "DisplayName")
		}
		out = append(out, Install{ID: id, Name: name, Dir: filepath.Clean(dir)}) // InstallDir utilise des « / »
	}
	return out
}

// BattleNetInstalls lit les jeux Battle.net : ils sont désinstallés par le
// « Blizzard Uninstaller » de Battle.net.
func BattleNetInstalls() []Install {
	var out []Install
	seen := map[string]bool{}
	for _, base := range []string{uninstall32, uninstall64} {
		for _, sub := range subKeys(registry.LOCAL_MACHINE, base) {
			path := base + `\` + sub
			un := strings.ToLower(readRegString(registry.LOCAL_MACHINE, path, "UninstallString"))
			name := readRegString(registry.LOCAL_MACHINE, path, "DisplayName")
			dir := readRegString(registry.LOCAL_MACHINE, path, "InstallLocation")
			if !strings.Contains(un, "blizzard uninstaller") || dir == "" || strings.EqualFold(name, "Battle.net") {
				continue
			}
			if seen[files.PathKey(dir)] {
				continue
			}
			seen[files.PathKey(dir)] = true
			out = append(out, Install{Name: name, Dir: filepath.Clean(dir)})
		}
	}
	return out
}
