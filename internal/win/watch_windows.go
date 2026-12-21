package win

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Surveillance des dossiers et des clés du registre où apparaissent les nouveaux jeux. Chaque
// surveillance a sa goroutine, qui attend un changement ou l'arrêt (Watch.Close).

// Watch : une surveillance en cours.
type Watch struct {
	stop windows.Handle // événement : demande d'arrêt
	done chan struct{}
	once sync.Once
}

// Close arrête la surveillance et attend la fin de sa goroutine.
func (w *Watch) Close() {
	if w == nil {
		return
	}
	w.once.Do(func() {
		windows.SetEvent(w.stop)
		<-w.done
		windows.CloseHandle(w.stop)
	})
}

// Alive indique si la surveillance tourne encore : elle s'arrête seule si le dossier disparaît.
func (w *Watch) Alive() bool {
	select {
	case <-w.done:
		return false
	default:
		return true
	}
}

func newWatch() (*Watch, error) {
	stop, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, err
	}
	return &Watch{stop: stop, done: make(chan struct{})}, nil
}

// Actions d'un DirChange.
const (
	ChangeAdded    = windows.FILE_ACTION_ADDED
	ChangeRemoved  = windows.FILE_ACTION_REMOVED
	ChangeModified = windows.FILE_ACTION_MODIFIED
	ChangeOldName  = windows.FILE_ACTION_RENAMED_OLD_NAME
	ChangeNewName  = windows.FILE_ACTION_RENAMED_NEW_NAME
	ChangeUnknown  = 0 // trop de changements d'un coup : Windows ne dit pas lesquels
)

// DirChange : un fichier ou un dossier ajouté, retiré, modifié ou renommé.
type DirChange struct {
	Name   string // relatif au dossier surveillé ; vide avec ChangeUnknown
	Action int
}

// WatchDir surveille le premier niveau du dossier dir, sans ses sous-dossiers : rien de ce qui
// est écrit dans le dossier d'un jeu n'est signalé. dirs : dossiers créés, retirés ou renommés ;
// sinon fichiers créés, retirés, renommés ou modifiés. onChange est appelé sur la goroutine de
// la surveillance.
func WatchDir(dir string, dirs bool, onChange func([]DirChange)) (*Watch, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(p, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		windows.CloseHandle(h)
		return nil, err
	}
	w, err := newWatch()
	if err != nil {
		windows.CloseHandle(ev)
		windows.CloseHandle(h)
		return nil, err
	}
	mask := uint32(windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_LAST_WRITE)
	if dirs {
		mask = windows.FILE_NOTIFY_CHANGE_DIR_NAME
	}
	buf := make([]byte, 64<<10) // aligné sur 8 octets (alloué par Go), comme Windows le demande
	ov := &windows.Overlapped{HEvent: ev}
	read := func() error {
		windows.ResetEvent(ev)
		return windows.ReadDirectoryChanges(h, &buf[0], uint32(len(buf)), false, mask, nil, ov, 0)
	}
	// Les lectures sont toutes demandées depuis le même thread : une lecture en cours peut être
	// annulée quand le thread qui l'a demandée se termine. Le premier résultat revient à
	// l'appelant (dossier réseau qui ne permet pas la surveillance…).
	started := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(w.done)
		defer windows.CloseHandle(h)
		defer windows.CloseHandle(ev)
		if err := read(); err != nil {
			started <- err
			return
		}
		started <- nil
		for {
			i, err := windows.WaitForMultipleObjects([]windows.Handle{w.stop, ev}, false, windows.INFINITE)
			if err != nil || i != windows.WAIT_OBJECT_0+1 {
				windows.CancelIoEx(h, ov)
				var n uint32
				windows.GetOverlappedResult(h, ov, &n, true) // attendre l'annulation : buf et ov sont encore utilisés
				return
			}
			var n uint32
			if err := windows.GetOverlappedResult(h, ov, &n, false); err != nil {
				return // dossier supprimé, disque débranché : la prochaine mise à jour de la liste réessaiera
			}
			if changes := parseChanges(buf[:n]); len(changes) > 0 {
				onChange(changes)
			}
			if err := read(); err != nil {
				return
			}
		}
	}()
	if err := <-started; err != nil {
		windows.CloseHandle(w.stop)
		return nil, err
	}
	return w, nil
}

// parseChanges lit les FILE_NOTIFY_INFORMATION de buf. Vide : le tampon a débordé.
func parseChanges(buf []byte) []DirChange {
	if len(buf) == 0 {
		return []DirChange{{Action: ChangeUnknown}}
	}
	var out []DirChange
	for off := 0; off+12 <= len(buf); {
		info := (*windows.FileNotifyInformation)(unsafe.Pointer(&buf[off]))
		size := int(info.FileNameLength) / 2
		if off+12+size*2 > len(buf) {
			break
		}
		name := windows.UTF16ToString(unsafe.Slice(&info.FileName, size))
		out = append(out, DirChange{Name: name, Action: int(info.Action)})
		if info.NextEntryOffset == 0 {
			break
		}
		off += int(info.NextEntryOffset)
	}
	return out
}

// Clés du registre surveillées, par launcher (voir UbisoftInstalls, BattleNetInstalls).
const ubisoftInstallsKey = `SOFTWARE\WOW6432Node\Ubisoft\Launcher\Installs`

// WatchUbisoft surveille la liste des jeux installés par Ubisoft Connect.
func WatchUbisoft(onChange func()) ([]*Watch, error) {
	return watchKeys(onChange, regPath{registry.LOCAL_MACHINE, ubisoftInstallsKey, true})
}

// WatchBattleNet surveille les programmes installés (32 et 64 bits), parmi lesquels Battle.net
// déclare ses jeux. N'importe quelle installation déclenche donc un changement.
func WatchBattleNet(onChange func()) ([]*Watch, error) {
	return watchKeys(onChange, regPath{registry.LOCAL_MACHINE, uninstall32, false}, regPath{registry.LOCAL_MACHINE, uninstall64, false})
}

type regPath struct {
	root    registry.Key
	path    string
	subtree bool // valeurs et sous-clés de toutes les sous-clés ; sinon seulement les sous-clés ajoutées ou retirées
}

func watchKeys(onChange func(), paths ...regPath) ([]*Watch, error) {
	var out []*Watch
	var errs []error
	for _, p := range paths {
		w, err := watchKey(p, onChange)
		if err != nil {
			errs = append(errs, fmt.Errorf(`%s : %w`, p.path, err))
			continue
		}
		out = append(out, w)
	}
	return out, errors.Join(errs...)
}

func watchKey(p regPath, onChange func()) (*Watch, error) {
	k, err := registry.OpenKey(p.root, p.path, registry.NOTIFY|registry.WOW64_64KEY)
	if err != nil {
		return nil, err
	}
	ev, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		k.Close()
		return nil, err
	}
	w, err := newWatch()
	if err != nil {
		windows.CloseHandle(ev)
		k.Close()
		return nil, err
	}
	// Sans THREAD_AGNOSTIC, l'inscription prend fin avec le thread qui l'a faite : une goroutine
	// peut changer de thread.
	filter := uint32(windows.REG_NOTIFY_CHANGE_NAME | windows.REG_NOTIFY_THREAD_AGNOSTIC)
	if p.subtree {
		filter |= windows.REG_NOTIFY_CHANGE_LAST_SET
	}
	arm := func() error { return windows.RegNotifyChangeKeyValue(windows.Handle(k), p.subtree, filter, ev, true) }
	if err := arm(); err != nil {
		windows.CloseHandle(w.stop)
		windows.CloseHandle(ev)
		k.Close()
		return nil, err
	}
	go func() {
		defer close(w.done)
		defer k.Close()
		defer windows.CloseHandle(ev)
		for {
			i, err := windows.WaitForMultipleObjects([]windows.Handle{w.stop, ev}, false, windows.INFINITE)
			if err != nil || i != windows.WAIT_OBJECT_0+1 {
				return
			}
			onChange()
			// Une notification ne vaut qu'une fois : on se réinscrit pour la suivante.
			if arm() != nil {
				return
			}
		}
	}()
	return w, nil
}
