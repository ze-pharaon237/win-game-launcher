package config

import "gamelauncher/internal/testutil"

var writeFile = testutil.WriteFile

const robloxAppID = "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game"

// testSettings : réglages par défaut, avec les changements donnés.
func testSettings(change func(*Settings)) Settings {
	s := Defaults()
	if change != nil {
		change(&s)
	}
	return s
}
