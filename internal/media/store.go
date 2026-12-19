package media

import (
	"net/http"
	"time"

	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/sources/msstore"
)

// Fiches du Microsoft Store (jeux Windows), gardées dans details.json avec les fiches Steam.

// StoreProduct renvoie la fiche du Store d'un paquet : celle du cache, ou une
// nouvelle si elle manque ou est périmée. fetched indique qu'elle vient d'être
// demandée au Store. En cas d'erreur réseau, la fiche en cache (même périmée) est gardée.
func (c *DetailsCache) StoreProduct(client *http.Client, family string) (p game.StoreProduct, fetched bool) {
	p, stale := c.getStore(family, time.Now())
	if !stale {
		return p, false
	}
	fresh, err := msstore.Fetch(client, family)
	if err != nil {
		logging.Warn("store", "", "%s : Microsoft Store injoignable : %v", family, err)
		return p, false
	}
	c.putStore(family, fresh)
	if fresh.Found {
		logging.Info("store", "", "%s : fiche du Microsoft Store téléchargée (%q, %s)", family, fresh.Title, fresh.ProductID)
	} else {
		logging.Warn("store", "", "%s : inconnu du Microsoft Store (pas de nom ni de jaquette)", family)
	}
	return fresh, true
}
