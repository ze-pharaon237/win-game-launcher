package main

import (
	"fmt"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Choix d'un dossier avec la fenêtre de l'Explorateur de Windows (IFileOpenDialog en
// mode dossier : barre d'adresse, favoris, recherche), et non l'ancienne fenêtre
// « Rechercher un dossier » en arborescence. Appelée depuis une fonction liée à la
// WebView, donc sur le thread de la fenêtre, où COM est déjà initialisé par WebView2.

var (
	shell32                          = windows.NewLazySystemDLL("shell32.dll")
	procSHCreateItemFromParsingNameW = shell32.NewProc("SHCreateItemFromParsingName")
	ole32                            = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance             = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree                = ole32.NewProc("CoTaskMemFree")
)

var (
	clsidFileOpenDialog = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidFileOpenDialog   = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidShellItem        = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

// Rangs des méthodes dans la table des interfaces COM (IUnknown compris).
const (
	comRelease          = 2
	dlgShow             = 3
	dlgSetOptions       = 9
	dlgGetOptions       = 10
	dlgSetFolder        = 12
	dlgSetTitle         = 17
	dlgSetOkButtonLabel = 18
	dlgGetResult        = 20
	itemGetDisplayName  = 5

	fosPickFolders     = 0x20
	fosForceFileSystem = 0x40
	fosPathMustExist   = 0x800
	sigdnFileSysPath   = 0x80058000
	hrCancelled        = 0x800704C7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
	clsctxInprocServer = 0x1
)

// comCall appelle la méthode n° idx de l'objet COM obj.
func comCall(obj uintptr, idx int, args ...uintptr) uint32 {
	vtbl := *(**[32]uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&obj)))
	r, _, _ := syscall.SyscallN(vtbl[idx], append([]uintptr{obj}, args...)...)
	return uint32(r)
}

func utf16Ptr(s string) uintptr {
	p, _ := windows.UTF16PtrFromString(s)
	return uintptr(unsafe.Pointer(p))
}

// pickFolder renvoie "" si l'utilisateur annule. start : dossier ouvert au départ (s'il
// existe), sinon le dernier dossier choisi, retenu par Windows.
func pickFolder(owner uintptr, title, start string) (string, error) {
	var dlg uintptr
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg))); uint32(hr) != 0 {
		return "", fmt.Errorf("fenêtre de choix du dossier indisponible (0x%08X)", uint32(hr))
	}
	defer comCall(dlg, comRelease)

	var opts uint32
	comCall(dlg, dlgGetOptions, uintptr(unsafe.Pointer(&opts)))
	comCall(dlg, dlgSetOptions, uintptr(opts|fosPickFolders|fosForceFileSystem|fosPathMustExist))
	comCall(dlg, dlgSetTitle, utf16Ptr(title))
	comCall(dlg, dlgSetOkButtonLabel, utf16Ptr("Choisir ce dossier"))
	if start != "" {
		var folder uintptr
		if hr, _, _ := procSHCreateItemFromParsingNameW.Call(utf16Ptr(start), 0,
			uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&folder))); uint32(hr) == 0 {
			comCall(dlg, dlgSetFolder, folder)
			comCall(folder, comRelease)
		}
	}

	switch hr := comCall(dlg, dlgShow, owner); hr {
	case 0:
	case hrCancelled:
		return "", nil
	default:
		return "", fmt.Errorf("fenêtre de choix du dossier : erreur 0x%08X", hr)
	}
	var item uintptr
	if hr := comCall(dlg, dlgGetResult, uintptr(unsafe.Pointer(&item))); hr != 0 {
		return "", fmt.Errorf("dossier choisi illisible (0x%08X)", hr)
	}
	defer comCall(item, comRelease)
	var name *uint16
	if hr := comCall(item, itemGetDisplayName, sigdnFileSysPath, uintptr(unsafe.Pointer(&name))); hr != 0 || name == nil {
		return "", fmt.Errorf("cet emplacement n'est pas un dossier du disque")
	}
	defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(name)))
	return windows.UTF16PtrToString(name), nil
}
