package msstore

import (
	"strings"
	"testing"
)

const robloxAppID = "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game"

func TestAppID(t *testing.T) {
	valid := []string{robloxAppID, "Microsoft.624F8B84B80_8wekyb3d8bbwe!ForzaHorizon5", "Microsoft.MinecraftUWP_8wekyb3d8bbwe!App"}
	for _, id := range valid {
		if !ValidAppID(id) {
			t.Errorf("%q devrait être valide", id)
		}
	}
	invalid := []string{
		"", "Roblox", "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr", // pas d'appli
		"Microsoft.WindowsCalculator_8wekyb3d8bbwe!App extra",      // espace
		`Foo_55nm5eh3cm0pr!App"&calc`,                              // guillemet, &
		"{6D809377-6AF0-444B-8957-A3773F02200E}\\Steam\\steam.exe", // appli Win32 de Get-StartApps
		"ROBLOXCorporation.RobloxGDK_short!Game",                   // identifiant d'éditeur trop court
	}
	for _, id := range invalid {
		if ValidAppID(id) {
			t.Errorf("%q devrait être refusé", id)
		}
	}

	if got := cleanAppID(`  "shell:AppsFolder\` + robloxAppID + `"  `); got != robloxAppID {
		t.Errorf("cleanAppID : %q", got)
	}
	got := CleanAppIDList([]string{robloxAppID, " ", strings.ToLower(robloxAppID), "shell:appsfolder\\" + robloxAppID})
	if len(got) != 1 || got[0] != robloxAppID {
		t.Errorf("cleanAppIDList : %q", got)
	}
	if bad := InvalidAppIDs([]string{robloxAppID, "Roblox"}); len(bad) != 1 || bad[0] != "Roblox" {
		t.Errorf("invalidAppIDs : %q", bad)
	}
	if f := PackageFamily(robloxAppID); f != "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr" {
		t.Errorf("packageFamily : %q", f)
	}
	for id, want := range map[string]string{
		robloxAppID: "Roblox GDK",
		"Microsoft.624F8B84B80_8wekyb3d8bbwe!ForzaHorizon5": "Microsoft.624F8B84B80",
		"Microsoft.MinecraftUWP_8wekyb3d8bbwe!App":          "Minecraft UWP",
	} {
		if got := appIDName(id); got != want {
			t.Errorf("appIDName(%q) = %q, attendu %q", id, got, want)
		}
	}
}

func TestStoreTitle(t *testing.T) {
	for in, want := range map[string]string{
		"Roblox - Windows":                  "Roblox",
		"Minecraft for Windows":             "Minecraft",
		"Forza Horizon 5":                   "Forza Horizon 5",
		"Some Game (PC)":                    "Some Game",
		"Windows":                           "Windows",
		"Halo: The Master Chief Collection": "Halo: The Master Chief Collection",
	} {
		if got := storeTitle(in); got != want {
			t.Errorf("storeTitle(%q) = %q, attendu %q", in, got, want)
		}
	}
}

// Réponse de displaycatalog réduite à ce qui sert, d'après celle de Roblox.
const storeRobloxJSON = `{"BigIds":["9PMF91N3LZ3M"],"Products":[{
  "ProductId":"9PMF91N3LZ3M","ProductKind":"Game",
  "LocalizedProperties":[{
    "DeveloperName":"","PublisherName":"Roblox Corporation",
    "ProductTitle":"Roblox - Windows","ShortDescription":"",
    "ProductDescription":"ROBLOX : DES JEUX FABULEUX.\r\n\r\nJoue gratuitement &amp; avec tes amis.",
    "Images":[
      {"ImagePurpose":"Logo","Uri":"//store-images.s-microsoft.com/image/apps.1.logo","Width":300,"Height":300},
      {"ImagePurpose":"BoxArt","Uri":"//store-images.s-microsoft.com/image/apps.2.boxart","Width":1080,"Height":1080},
      {"ImagePurpose":"SuperHeroArt","Uri":"//store-images.s-microsoft.com/image/apps.3.hero","Width":1920,"Height":1080},
      {"ImagePurpose":"Poster","Uri":"//store-images.s-microsoft.com/image/apps.4.poster","Width":1440,"Height":2160},
      {"ImagePurpose":"Screenshot","Uri":"//store-images.s-microsoft.com/image/apps.5.shot","Width":1920,"Height":1080}]}],
  "MarketProperties":[{"OriginalReleaseDate":"2025-09-11T17:00:00.0000000Z"}],
  "Properties":{"Category":"Action & adventure","Categories":["Action & adventure","Family & kids","Other","Racing & flying"]}
}]}`

func TestParseStoreLookup(t *testing.T) {
	p, err := parseStoreLookup([]byte(storeRobloxJSON))
	if err != nil || !p.Found {
		t.Fatalf("%+v %v", p, err)
	}
	if p.ProductID != "9PMF91N3LZ3M" || p.Title != "Roblox - Windows" || p.Publisher != "Roblox Corporation" || p.Developer != "" {
		t.Errorf("identité : %+v", p)
	}
	if p.Description != "ROBLOX : DES JEUX FABULEUX. Joue gratuitement & avec tes amis." {
		t.Errorf("description (ShortDescription vide : ProductDescription) : %q", p.Description)
	}
	if p.Released != "11 sept. 2025" {
		t.Errorf("date : %q", p.Released)
	}
	if strings.Join(p.Genres, ",") != "Action et aventure,Famille et enfants,Course et pilotage" {
		t.Errorf("genres (traduits, « Other » écarté) : %q", p.Genres)
	}
	if p.Cover != "https://store-images.s-microsoft.com/image/apps.4.poster?w=600" ||
		p.Hero != "https://store-images.s-microsoft.com/image/apps.3.hero?w=1920" ||
		p.Icon != "https://store-images.s-microsoft.com/image/apps.1.logo" {
		t.Errorf("images : cover=%q hero=%q icon=%q", p.Cover, p.Hero, p.Icon)
	}

	empty, err := parseStoreLookup([]byte(`{"BigIds":[],"HasMorePages":false,"Products":[],"TotalResultCount":0}`))
	if err != nil || empty.Found || empty.Checked.IsZero() {
		t.Errorf("paquet inconnu : %+v %v", empty, err)
	}
	if storeDate("1753-01-01T00:00:00.0000000Z") != "" || storeDate("") != "" {
		t.Error("date bidon du Store : doit être ignorée")
	}
}
