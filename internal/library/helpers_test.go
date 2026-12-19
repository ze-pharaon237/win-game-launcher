package library

import (
	"gamelauncher/internal/config"
	"gamelauncher/internal/testutil"
)

var (
	writeFile  = testutil.WriteFile
	jsonString = testutil.JSONString
	captureLog = testutil.CaptureLog
)

const (
	mb          = testutil.MB
	robloxAppID = "ROBLOXCorporation.RobloxGDK_55nm5eh3cm0pr!Game"
)

// testSettings : réglages par défaut, avec les changements donnés.
func testSettings(change func(*config.Settings)) config.Settings {
	s := config.Defaults()
	if change != nil {
		change(&s)
	}
	return s
}
