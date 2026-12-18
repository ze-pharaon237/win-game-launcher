//go:build live

package main

import (
	"net/http"
	"testing"
	"time"
)

// Test contre le vrai Steam Store, lancé seulement à la demande :
//
//	docker run ... go test -tags live -run TestLiveCovers -v
func TestLiveCovers(t *testing.T) {
	cache := loadCoverCache("")
	client := &http.Client{Timeout: 15 * time.Second}
	for _, name := range []string{
		"Age of Empires IV", "Alan Wake 2", "Bus Simulator 27", "Forza Horizon 6", "skate.",
		"Horizon Forbiden West", "Taxi Life - A City Friving Simulator",
	} {
		id, err := lookupCover(client, cache, Game{Name: name})
		t.Logf("%-40s -> %d %v", name, id, err)
		time.Sleep(time.Second)
	}
}

// Téléchargement réel des jaquettes, y compris des jeux récents (adresses avec identifiant).
func TestLiveImages(t *testing.T) {
	cs := newCoverStore(t.TempDir(), &http.Client{Timeout: 20 * time.Second})
	games := []Game{
		{ID: "a", Name: "skate.", SteamAppID: 3354750},
		{ID: "b", Name: "Forza Horizon 6", SteamAppID: 2483190},
		{ID: "c", Name: "Bus Simulator 27", SteamAppID: 2397320},
		{ID: "d", Name: "Age of Empires IV", SteamAppID: 1466860},
		{ID: "e", Name: "Horizon Forbidden West", SteamAppID: 2420110},
		{ID: "f", Name: "Taxi Life", SteamAppID: 1351240},
	}
	ok := map[string]bool{}
	cs.fetchCovers(games, "", func(g Game, key string) { ok[g.Name] = true })
	for _, g := range games {
		t.Logf("%-25s -> en cache : %v", g.Name, ok[g.Name])
	}
}
