package app

import (
	"errors"
	"time"

	"gamelauncher/internal/files"
	"gamelauncher/internal/game"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/media"
	"gamelauncher/internal/sources/msstore"
	"gamelauncher/internal/win"
)

// Jaquettes et fiches des jeux, préparées en arrière-plan.

// gameDetails prépare la fiche d'un jeu en arrière-plan. Elle arrive dans
// window.onDetails({id, details}) ; une seconde fois avec la taille du dossier
// si elle n'était pas encore connue (sizeBytes vaut -1 en attendant).
func (a *app) gameDetails(id string) error {
	g, err := a.game(id)
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.detailsBusy[id] {
		a.mu.Unlock()
		return nil
	}
	a.detailsBusy[id] = true
	s := a.settings
	a.mu.Unlock()

	go func() {
		defer func() {
			a.mu.Lock()
			delete(a.detailsBusy, id)
			a.mu.Unlock()
		}()
		steamRoot := s.Steam.Path
		if steamRoot == "" {
			steamRoot = win.SteamPath()
		}
		src := media.DetailsSource{
			Client: a.http, Images: a.images, Cache: a.details, SteamRoot: steamRoot,
			FindSteam: func(g game.Game) int {
				if e, ok := a.covers.Get(g.Name); ok && (e.AppID != 0 || time.Since(e.Checked) < media.CoverRetryAfter) {
					return e.AppID
				}
				if !s.Covers.SteamSearch {
					return 0
				}
				appID, err := media.LookupCover(a.http, a.covers, g)
				if err != nil {
					logging.Warn("details", "", "%q : recherche sur le Steam Store impossible : %v", g.Name, err)
				}
				return appID
			},
			CoverFound: func(g game.Game) { a.images.FetchCovers([]game.Game{g}, steamRoot, a.coverReady) },
			Store: func(g game.Game) game.StoreProduct {
				p, fetched := a.details.StoreProduct(a.http, msstore.PackageFamily(g.AppID))
				if fetched {
					a.startScan() // nom et jaquette du Store dans la bibliothèque
				}
				return p
			},
		}
		d := src.Load(g)
		if d.Hero != "" {
			d.Hero = a.images.URL(d.Hero)
		}
		if d.Logo != "" {
			d.Logo = a.images.URL(d.Logo)
		}
		if d.Icon != "" {
			d.Icon = a.images.URL(d.Icon)
		}
		a.mu.Lock()
		size, known := a.sizes[id]
		a.mu.Unlock()
		d.SizeBytes = -1
		if known {
			d.SizeBytes = size
		}
		a.eval("onDetails", map[string]any{"id": id, "details": d})
		if known || !files.IsDir(g.InstallDir) {
			return
		}
		size = files.DirSize(g.InstallDir)
		a.mu.Lock()
		a.sizes[id] = size
		a.mu.Unlock()
		d.SizeBytes = size
		a.eval("onDetails", map[string]any{"id": id, "details": d})
	}()
	return nil
}

// coverReady enregistre une jaquette mise en cache et l'envoie à l'interface.
func (a *app) coverReady(g game.Game, key string) {
	u := a.images.URL(key)
	a.mu.Lock()
	if cur, ok := a.games[g.ID]; ok {
		cur.Cover, cur.SteamAppID = u, g.SteamAppID
		a.games[g.ID] = cur
	}
	a.mu.Unlock()
	a.eval("onCover", map[string]string{"id": g.ID, "cover": u})
}

// coverPass télécharge les jaquettes manquantes, puis cherche sur le Steam
// Store celles des jeux inconnus. Une seule passe à la fois.
func (a *app) coverPass(list, todo []game.Game, steamRoot string) {
	a.coverMu.Lock()
	defer a.coverMu.Unlock()

	// Jeux dont la jaquette est en cours : l'interface les distingue des jeux
	// sans jaquette. Chaque envoi remplace la liste précédente ; wait : pause
	// imposée par le Steam Store (trop de requêtes), 0 sinon. La page reçoit sa
	// fin (until, millisecondes Unix) : juste même si le message lui arrive plus
	// tard (fenêtre réduite, voir pageQueue).
	pending := media.CoverPending(list, todo, a.images.HasFailed)
	sendPending := func(wait time.Duration) {
		ids := make([]string, 0, len(pending))
		for id := range pending {
			ids = append(ids, id)
		}
		until := int64(0)
		if wait > 0 {
			until = time.Now().Add(wait).UnixMilli()
		}
		a.eval("onCoverPending", map[string]any{"ids": ids, "until": until})
	}
	sendPending(0)

	// Jeux Windows : fiche du Microsoft Store (nom, jaquette) à demander ou à
	// rafraîchir. S'il y en a une nouvelle, on refait un scan (sans réseau) pour
	// afficher le vrai nom ; sa passe de jaquettes téléchargera l'image.
	newStore := false
	storeWait := map[string]bool{} // jeux Windows dont la jaquette arrivera avec ce nouveau scan
	for _, g := range list {
		if g.Source == "windows" {
			if _, fetched := a.details.StoreProduct(a.http, msstore.PackageFamily(g.AppID)); fetched {
				newStore = true
				if g.Cover == "" {
					storeWait[g.ID] = true
				}
			}
		}
	}
	if newStore {
		defer a.startScan()
	}

	a.images.FetchCovers(list, steamRoot, a.coverReady)

	// Téléchargements finis : il ne reste que les recherches sur le Steam Store.
	wanted := map[string]bool{}
	for _, g := range todo {
		wanted[g.ID] = true
	}
	for id := range pending {
		if !wanted[id] && !storeWait[id] {
			delete(pending, id)
		}
	}
	sendPending(0)
	defer func() {
		// Fin de la passe (ou recherche interrompue) : plus rien en cours, sauf
		// les jeux Windows dont le nouveau scan va chercher la jaquette.
		pending = storeWait
		sendPending(0)
	}()

	if len(todo) > 0 {
		logging.Info("covers", "", "recherche de %d jeux sur le Steam Store", len(todo))
		found, waits := 0, 0
		for i := 0; i < len(todo); i++ {
			g := todo[i]
			if i > 0 {
				time.Sleep(time.Second) // rester poli avec le Steam Store
			}
			appID, err := media.LookupCover(a.http, a.covers, g)
			if errors.Is(err, media.ErrRateLimited) && waits < 3 {
				waits++
				logging.Warn("covers", "", "%v : pause d'une minute avant de reprendre (%q)", err, g.Name)
				sendPending(time.Minute)
				time.Sleep(time.Minute)
				sendPending(0)
				i-- // même jeu
				continue
			}
			if err != nil {
				logging.Warn("covers", "", "recherche de jaquettes interrompue : %v (elle reprendra au prochain scan)", err)
				break
			}
			if appID != 0 {
				found++
				g.SteamAppID = appID
				a.images.FetchCovers([]game.Game{g}, steamRoot, a.coverReady)
			}
			delete(pending, g.ID)
			sendPending(0)
		}
		logging.Info("covers", "", "recherche terminée : %d jeux trouvés sur %d", found, len(todo))
	}

	// Les images des jeux qui ne sont plus là sont supprimées du cache.
	keep := map[string]bool{}
	a.mu.Lock()
	for _, g := range a.games {
		if k := media.CoverKey(g); k != "" {
			keep[k] = true
		}
	}
	a.mu.Unlock()
	a.images.Prune(keep)
}
