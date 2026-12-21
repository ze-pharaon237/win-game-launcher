package steam

import (
	"path/filepath"
	"reflect"
	"testing"

	"gamelauncher/internal/testutil"
)

func TestLibraries(t *testing.T) {
	root := t.TempDir()
	steam := filepath.Join(root, "Steam")
	lib2 := filepath.Join(root, "SteamLibrary")
	testutil.WriteFile(t, filepath.Join(steam, "steamapps", "libraryfolders.vdf"), `"libraryfolders" {
		"0" { "path" "`+steam+`" }
		"1" { "path" "`+lib2+`" }
	}`, 0)
	testutil.WriteFile(t, filepath.Join(lib2, "steamapps", "appmanifest_1.acf"), "", 0)
	// lib2 aussi ajoutée à la main (avec steamapps) : une seule fois ; un dossier sans steamapps est ignoré.
	got := Libraries([]string{steam, filepath.Join(lib2, "steamapps"), filepath.Join(root, "absent")})
	if want := []string{steam, lib2}; !reflect.DeepEqual(got, want) {
		t.Errorf("Libraries = %v, attendu %v", got, want)
	}
}

func TestWatchedFile(t *testing.T) {
	for name, want := range map[string]bool{
		"appmanifest_570.acf": true, "AppManifest_570.ACF": true, "libraryfolders.vdf": true,
		"appmanifest_570.acf.tmp": false, "workshop": false, "downloading": false,
	} {
		if WatchedFile(name) != want {
			t.Errorf("WatchedFile(%q) != %v", name, want)
		}
	}
}
