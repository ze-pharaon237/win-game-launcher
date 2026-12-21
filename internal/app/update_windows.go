package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"gamelauncher/internal/config"
	"gamelauncher/internal/files"
	"gamelauncher/internal/logging"
	"gamelauncher/internal/update"
	"gamelauncher/internal/win"
)

// Nouvelle version : vérification dans les releases GitHub du dépôt (internal/update), affichée
// dans Paramètres > À propos (window.onUpdate), par un bouton à côté de « Paramètres » et au
// survol de l'icône de notification.
//
// Avec le réglage « La télécharger », le fichier est téléchargé dès qu'une version est trouvée,
// mais jamais installé sans qu'on le demande : le bouton change pour dire qu'elle est prête.
// Installation (bouton « Installer », ou le bouton de l'en-tête une fois téléchargée) :
//   - appli installée (uninstall.exe à côté de l'exe) : le setup de la release, sans fenêtre
//     (/S /UPDATE), qui attend la fermeture de l'appli puis la relance ;
//   - exe portable : l'exe de la release remplace celui-ci (l'ancien devient .old, supprimé au
//     démarrage suivant), puis il est relancé.
// Le fichier est téléchargé dans updates\ et vérifié avec SHA256SUMS.txt. Il y reste d'un démarrage à
// l'autre (pas de nouveau téléchargement) jusqu'à ce que sa version soit installée.

const (
	updatesDir      = "updates"
	updateFirstWait = 3 * time.Second // après le démarrage, avant la première vérification
	updateTick      = 5 * time.Minute // l'heure de la prochaine vérification est revue à ce rythme
	updateRetry     = time.Hour       // après un échec (réseau…), pas de nouvel essai automatique avant
	argUpdated      = "--updated"     // relancée après une mise à jour
	argHidden       = "--hidden"      // relancée sans ouvrir la fenêtre (elle était cachée)
)

type updater struct {
	mu        sync.Mutex
	checking  bool
	busy      string          // "download" ou "install" en cours, vide sinon
	latest    *update.Release // version plus récente que celle-ci, nil si aucune connue
	err       string          // erreur de la dernière opération
	checkedAt int64           // dernière vérification réussie (secondes Unix)
	ready     string          // fichier téléchargé pour latest, prêt à installer
}

// updateView : ce que la page affiche (onUpdate, goGetUpdate).
type updateView struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"` // version plus récente disponible, vide sinon
	URL       string `json:"url"`    // page de la release
	Checking  bool   `json:"checking"`
	Busy      string `json:"busy"`
	Error     string `json:"error"`
	CheckedAt int64  `json:"checkedAt"`
	Portable  bool   `json:"portable"`
	Ready     bool   `json:"ready"`
	Updated   bool   `json:"updated"` // cette instance vient d'être installée par une mise à jour
}

func userAgent() string { return "ngblays-game-launcher/" + appVersion }

// portable : exe lancé sans installeur (pas d'uninstall.exe à côté).
func (a *app) portable() bool { return !files.IsFile(filepath.Join(a.exeDir, "uninstall.exe")) }

func (a *app) updateView() updateView {
	u := &a.upd
	u.mu.Lock()
	defer u.mu.Unlock()
	v := updateView{Current: appVersion, Checking: u.checking, Busy: u.busy, Error: u.err, CheckedAt: u.checkedAt,
		Portable: a.portable(), Ready: u.ready != "", Updated: hasArg(argUpdated)}
	if u.latest != nil {
		v.Latest, v.URL = u.latest.Version, u.latest.URL
	}
	if v.CheckedAt == 0 {
		a.mu.Lock()
		v.CheckedAt = a.settings.Updates.LastCheck
		a.mu.Unlock()
	}
	return v
}

func (a *app) sendUpdate() {
	a.eval("onUpdate", a.updateView())
	a.updateTrayTip()
}

// latestUpdate : version plus récente connue (vide sinon) et si elle est téléchargée, pour
// l'icône de notification.
func (a *app) latestUpdate() (version string, ready bool) {
	a.upd.mu.Lock()
	defer a.upd.mu.Unlock()
	if a.upd.latest == nil {
		return "", false
	}
	return a.upd.latest.Version, a.upd.ready != ""
}

// startUpdates : ménage après une mise à jour, puis vérifications automatiques : toujours au
// démarrage (ce qu'on sait d'une nouvelle version n'est gardé qu'en mémoire), puis selon
// l'intervalle tant que l'appli reste ouverte. Les réglages sont relus à chaque tour : un
// changement d'intervalle, ou la vérification automatique activée, compte tout de suite.
func (a *app) startUpdates() {
	if hasArg(argUpdated) {
		logging.Info("update", "", "mise à jour installée : version %s", appVersion)
	}
	go func() {
		time.Sleep(updateFirstWait)
		// L'instance précédente est fermée depuis longtemps : ses fichiers peuvent partir.
		if exe, err := os.Executable(); err == nil {
			if err := os.Remove(exe + ".old"); err == nil {
				logging.Info("update", exe+".old", "ancien exe supprimé")
			}
		}
		a.cleanUpdates("")

		var lastTry time.Time // zéro : pas encore vérifié depuis le démarrage
		for {
			a.mu.Lock()
			u := a.settings.Updates
			a.mu.Unlock()
			due := false
			if u.Auto {
				switch iv := u.Interval(); {
				case lastTry.IsZero():
					due = true
				case iv > 0:
					due = time.Since(time.Unix(u.LastCheck, 0)) >= iv && time.Since(lastTry) >= min(iv, updateRetry)
				}
			}
			if due {
				lastTry = time.Now()
				a.runCheck(false)
			}
			time.Sleep(updateTick)
		}
	}()
}

// cleanUpdates retire de updates\ ce qui ne sert plus : versions déjà installées (ou plus
// anciennes), téléchargements interrompus, et tout autre fichier que keep si keep est donné (une
// version téléchargée plus tôt, dépassée depuis). Un fichier d'une version plus récente que
// celle-ci reste, prêt à installer.
func (a *app) cleanUpdates(keep string) {
	dir := filepath.Join(a.exeDir, updatesDir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		v, ok := update.FileVersion(e.Name())
		if keep != "" && p != keep || !ok || !update.Newer(v, appVersion) {
			if os.RemoveAll(p) == nil {
				logging.Debug("update", p, "retiré du dossier des mises à jour")
			}
		}
	}
}

// downloaded : le fichier de la release r est déjà dans updates\ (téléchargé à un démarrage
// précédent). Son empreinte est vérifiée par update.Download.
func (a *app) downloaded(r update.Release) bool {
	asset := r.Setup
	if a.portable() {
		asset = r.Portable
	}
	return asset.Name != "" && files.IsFile(filepath.Join(a.exeDir, updatesDir, asset.Name))
}

// checkUpdate : bouton « Vérifier maintenant » (goCheckUpdate). Le résultat arrive dans onUpdate.
func (a *app) checkUpdate() {
	go a.runCheck(true)
}

func (a *app) runCheck(manual bool) {
	u := &a.upd
	u.mu.Lock()
	if u.checking || u.busy != "" {
		u.mu.Unlock()
		return
	}
	u.checking, u.err = true, ""
	u.mu.Unlock()
	a.sendUpdate()

	r, err := update.Latest(a.http, releaseRepo, userAgent())
	now := time.Now().Unix()
	u.mu.Lock()
	u.checking = false
	newer := false
	if err != nil {
		u.err = err.Error()
	} else {
		u.checkedAt = now
		newer = update.Newer(r.Version, appVersion)
		if !newer {
			u.latest, u.ready = nil, ""
		} else if u.latest == nil || u.latest.Version != r.Version {
			u.latest, u.ready = &r, ""
		}
	}
	u.mu.Unlock()

	how := "automatique"
	if manual {
		how = "demandée"
	}
	switch {
	case err != nil:
		logging.Warn("update", "", "vérification %s de la version impossible : %v", how, err)
	case newer:
		logging.Info("update", r.URL, "vérification %s : nouvelle version %s disponible (actuelle : %s)", how, r.Version, appVersion)
	default:
		logging.Info("update", "", "vérification %s : version %s à jour (dernière publiée : %s)", how, appVersion, r.Version)
	}
	if err == nil {
		a.saveLastCheck(now)
	}
	a.sendUpdate()

	a.mu.Lock()
	download := a.settings.Updates.Action == "download"
	a.mu.Unlock()
	// Téléchargée seulement : l'installation reste à demander. Déjà téléchargée à un démarrage
	// précédent : seulement vérifiée, et signalée comme prête.
	if newer && (download || a.downloaded(r)) {
		a.prepareUpdate(false)
	}
}

func (a *app) saveLastCheck(at int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.settings
	s.Updates.LastCheck = at
	if err := config.Save(a.settingsPath, s); err != nil {
		logging.Warn("update", a.settingsPath, "date de la vérification non enregistrée : %v", err)
		return
	}
	a.settings = s
}

// installUpdate : bouton « Installer » (goInstallUpdate). Télécharge si besoin, puis installe
// tout de suite : l'appli se ferme et revient dans la nouvelle version.
func (a *app) installUpdate() error {
	a.upd.mu.Lock()
	ok := a.upd.latest != nil
	a.upd.mu.Unlock()
	if !ok {
		return errors.New("aucune nouvelle version connue : vérifie d'abord")
	}
	go a.prepareUpdate(true)
	return nil
}

// prepareUpdate télécharge la nouvelle version si ce n'est pas déjà fait, puis l'installe si
// install est vrai (demandé par l'utilisateur).
func (a *app) prepareUpdate(install bool) {
	u := &a.upd
	u.mu.Lock()
	if u.latest == nil || u.busy != "" {
		u.mu.Unlock()
		return
	}
	r, path := *u.latest, u.ready
	if path == "" {
		u.busy, u.err = "download", ""
	}
	u.mu.Unlock()

	if path == "" {
		a.sendUpdate()
		asset := r.Setup
		if a.portable() {
			asset = r.Portable
		}
		logging.Info("update", asset.URL, "version %s : téléchargement (sauf si déjà là)", r.Version)
		dir := filepath.Join(a.exeDir, updatesDir)
		p, err := update.Download(a.http, asset, r.Sums, dir, userAgent())
		u.mu.Lock()
		u.busy = ""
		if err != nil {
			u.err = "téléchargement impossible : " + err.Error()
		} else if u.latest != nil && u.latest.Version == r.Version {
			u.ready = p
		}
		path = u.ready
		u.mu.Unlock()
		if err != nil {
			logging.Warn("update", asset.URL, "téléchargement de la version %s impossible : %v", r.Version, err)
			a.sendUpdate()
			return
		}
		a.cleanUpdates(p) // une version téléchargée plus tôt, dépassée depuis
		logging.Info("update", p, "version %s téléchargée et vérifiée (SHA-256), prête à installer", r.Version)
		a.sendUpdate()
	}
	if install && path != "" {
		a.w.Dispatch(a.applyUpdate)
	}
}

// applyUpdate lance l'installation du fichier téléchargé, puis ferme l'appli. Sur le thread de
// la fenêtre.
func (a *app) applyUpdate() {
	u := &a.upd
	u.mu.Lock()
	path := u.ready
	if path == "" || u.busy != "" {
		u.mu.Unlock()
		return
	}
	u.busy = "install"
	u.mu.Unlock()
	a.sendUpdate()

	hidden := win.State(a.hwnd()) == win.StateMinimized
	var err error
	if a.portable() {
		err = a.replaceExe(path, hidden)
	} else {
		args := "/S /UPDATE"
		if hidden {
			args += " /HIDDEN"
		}
		// /D : dernier paramètre, sans guillemets même avec des espaces (règle de NSIS).
		args += " /D=" + a.exeDir
		logging.Info("update", path, "installation : %s", args)
		err = win.ShellRun(path, args, filepath.Dir(path))
	}
	if err != nil {
		logging.Error("update", path, "installation de la mise à jour impossible : %v", err)
		u.mu.Lock()
		u.busy, u.err = "", "installation impossible : "+err.Error()
		u.mu.Unlock()
		a.sendUpdate()
		return
	}
	logging.Info("update", "", "fermeture pour la mise à jour")
	a.quit()
}

// replaceExe : exe portable. Windows laisse renommer un exe en cours d'exécution : l'actuel
// devient <exe>.old, le nouveau prend sa place et est lancé ; il attend la fin de celui-ci
// (argUpdated, voir Run).
func (a *app) replaceExe(newExe string, hidden bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("impossible de renommer %s : %w", filepath.Base(exe), err)
	}
	if err := os.Rename(newExe, exe); err != nil {
		os.Rename(old, exe)
		return fmt.Errorf("impossible de mettre le nouvel exe en place : %w", err)
	}
	args := argUpdated
	if hidden {
		args += " " + argHidden
	}
	logging.Info("update", exe, "exe remplacé, relance (%s)", args)
	if err := win.ShellRun(exe, args, a.exeDir); err != nil {
		// Rien ne s'est lancé : l'ancien exe reprend sa place, le nouveau reste à côté.
		os.Rename(exe, newExe)
		os.Rename(old, exe)
		return err
	}
	return nil
}

// openRelease ouvre la page de la nouvelle version dans le navigateur (goOpenRelease). L'adresse
// vient de GitHub, vérifiée par internal/update : toujours une page du dépôt.
func (a *app) openRelease() error {
	url := "https://github.com/" + releaseRepo + "/releases/latest"
	a.upd.mu.Lock()
	if a.upd.latest != nil && a.upd.latest.URL != "" {
		url = a.upd.latest.URL
	}
	a.upd.mu.Unlock()
	return win.ShellOpen(url, "")
}

// hasArg : l'option name est sur la ligne de commande.
func hasArg(name string) bool {
	for _, arg := range os.Args[1:] {
		if arg == name {
			return true
		}
	}
	return false
}
