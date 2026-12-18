package main

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Dossier d'installation des jeux Windows, demandé à Windows par le nom de
// famille du paquet (appmodel.h, Windows 10 et plus) :
// GetPackagesByPackageFamily donne le paquet installé pour l'utilisateur,
// GetPackagePathByFullName son dossier (C:\XboxGames\<jeu>\Content, ou
// C:\Program Files\WindowsApps\<paquet>, dont le contenu n'est pas toujours lisible).

var (
	kernel32                       = windows.NewLazySystemDLL("kernel32.dll")
	procGetPackagesByPackageFamily = kernel32.NewProc("GetPackagesByPackageFamily")
	procGetPackagePathByFullName   = kernel32.NewProc("GetPackagePathByFullName")
)

const errInsufficientBuffer = 122 // ERROR_INSUFFICIENT_BUFFER

// packageDirs renvoie le dossier de chaque paquet installé, par nom de famille
// en minuscules. Un paquet introuvable est signalé dans le journal.
func packageDirs(apps []string) map[string]string {
	dirs := map[string]string{}
	for _, id := range apps {
		if !validAppID(id) {
			continue
		}
		family := packageFamily(id)
		key := strings.ToLower(family)
		if _, done := dirs[key]; done {
			continue
		}
		dir, err := packageDir(family)
		switch {
		case err != nil:
			logWarn("windows", "", "%s : dossier d'installation inconnu : %v", family, err)
		case dir == "":
			logWarn("windows", "", "%s : Windows ne trouve pas ce paquet pour ton compte (jeu désinstallé ?)", family)
		default:
			logDebug("windows", dir, "%s : dossier d'installation", family)
			dirs[key] = dir
		}
	}
	return dirs
}

// packageDir : dossier du premier paquet installé de cette famille, vide si aucun.
func packageDir(family string) (string, error) {
	if err := procGetPackagesByPackageFamily.Find(); err != nil {
		return "", err
	}
	if err := procGetPackagePathByFullName.Find(); err != nil {
		return "", err
	}
	fam, err := windows.UTF16PtrFromString(family)
	if err != nil {
		return "", err
	}
	var count, bufLen uint32
	r, _, _ := procGetPackagesByPackageFamily.Call(uintptr(unsafe.Pointer(fam)),
		uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&bufLen)), 0)
	switch {
	case r == 0 && count == 0:
		return "", nil // pas installé
	case r != errInsufficientBuffer:
		return "", syscall.Errno(r)
	case count == 0 || bufLen == 0:
		return "", nil
	}
	names := make([]*uint16, count)
	buf := make([]uint16, bufLen)
	r, _, _ = procGetPackagesByPackageFamily.Call(uintptr(unsafe.Pointer(fam)),
		uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&names[0])),
		uintptr(unsafe.Pointer(&bufLen)), uintptr(unsafe.Pointer(&buf[0])))
	if r != 0 {
		return "", syscall.Errno(r)
	}
	if count == 0 || names[0] == nil {
		return "", nil
	}
	full := windows.UTF16PtrToString(names[0]) // pointe dans buf
	runtime.KeepAlive(buf)

	fullPtr, err := windows.UTF16PtrFromString(full)
	if err != nil {
		return "", err
	}
	var n uint32
	r, _, _ = procGetPackagePathByFullName.Call(uintptr(unsafe.Pointer(fullPtr)), uintptr(unsafe.Pointer(&n)), 0)
	if r != errInsufficientBuffer {
		return "", syscall.Errno(r)
	}
	if n == 0 {
		return "", nil
	}
	path := make([]uint16, n)
	r, _, _ = procGetPackagePathByFullName.Call(uintptr(unsafe.Pointer(fullPtr)),
		uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&path[0])))
	if r != 0 {
		return "", syscall.Errno(r)
	}
	return windows.UTF16ToString(path), nil
}
