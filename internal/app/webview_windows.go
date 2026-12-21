package app

import (
	"reflect"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"github.com/jchv/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"

	"gamelauncher/internal/logging"
)

// Fenêtre réduite ou cachée : la page ne doit presque plus rien consommer.
//
// Windows ne dit pas à WebView2 que sa fenêtre est réduite ou cachée. Sans rien faire, la page
// continue de dessiner chaque image (animations CSS, boucle de la manette, flous) comme si elle
// était à l'écran. On suit la recommandation de Microsoft :
//   - IsVisible = false : plus de rendu ni d'animations, requestAnimationFrame arrêté,
//     document.hidden vrai, minuteurs ralentis ;
//   - suspendDelay plus tard, TrySuspend : le processus de la page est mis en pause et Windows
//     peut récupérer sa mémoire.
//
// Pendant ce temps, Go n'envoie plus rien à la page (pageQueue) : elle reçoit tout à son retour.
// Elle reprend au retour de la fenêtre (Resume, puis IsVisible = true).
//
// go-webview2 ne donne pas accès au contrôleur WebView2 : on le lit dans son champ privé (la
// version est fixée dans go.mod). Si la lecture échoue (autre version), rien ne change : l'appli
// marche comme avant, mais consomme davantage une fois réduite (avertissement dans le journal).

const suspendDelay = 5 * time.Second

// Index dans les vtables (même ordre que pkg/edge de go-webview2 et que WebView2.h) :
//   - ICoreWebView2Controller : 3 pour IUnknown, puis get_IsVisible, put_IsVisible ;
//   - ICoreWebView2_3 : 3 pour IUnknown, 58 pour ICoreWebView2, 7 pour ICoreWebView2_2.
//
// put_IsVisible est appelé directement : PutIsVisible de go-webview2 renvoie la dernière erreur
// de Windows au lieu du résultat de WebView2 (« Invalid window handle » alors que tout va bien).
const (
	vtPutIsVisible = 4
	vtTrySuspend   = 68
	vtResume       = 69
)

// pageSleep met la page en pause. Ses méthodes tournent sur le thread de la fenêtre ; elles ne
// font rien sur un pageSleep nil (contrôleur introuvable).
type pageSleep struct {
	w      webview2.WebView
	chrome *edge.Chromium
	wv3    unsafe.Pointer // ICoreWebView2_3 ; nil si WebView2 Runtime est trop ancien (pas de suspension)

	hidden    bool
	suspended bool // TrySuspend demandé depuis la dernière reprise
	timer     *time.Timer
	gen       int // change à chaque nouveau délai : un ancien délai arrivé à terme est ignoré
}

func newPageSleep(w webview2.WebView, c *edge.Chromium) *pageSleep {
	if c == nil || c.GetController() == nil {
		logging.Warn("app", "", "contrôleur WebView2 introuvable : la page continuera de consommer fenêtre réduite")
		return nil
	}
	p := &pageSleep{w: w, chrome: c}
	if wv3 := c.GetICoreWebView2_3(); wv3 != nil {
		p.wv3 = unsafe.Pointer(wv3)
	} else {
		logging.Warn("app", "", "WebView2 Runtime trop ancien : pas de suspension de la page fenêtre réduite")
	}
	return p
}

// chromiumOf lit le champ privé browser de la WebView de go-webview2.
func chromiumOf(w webview2.WebView) *edge.Chromium {
	v := reflect.ValueOf(w)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return nil
	}
	f := v.Elem().FieldByName("browser")
	if !f.IsValid() || !f.CanAddr() {
		return nil
	}
	f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem()
	c, _ := f.Interface().(*edge.Chromium)
	return c
}

// setHidden : la fenêtre vient d'être réduite ou cachée (true), ou de réapparaître (false).
func (p *pageSleep) setHidden(hidden bool) {
	if p == nil || hidden == p.hidden {
		return
	}
	p.hidden = hidden
	if hidden {
		p.setVisible(false)
		p.scheduleSuspend()
		logging.Debug("app", "", "fenêtre réduite ou cachée : page en pause")
		return
	}
	p.cancelSuspend()
	p.resume()
	p.setVisible(true)
	logging.Debug("app", "", "fenêtre visible : page reprise")
}

func (p *pageSleep) setVisible(on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	if hr := comCall(unsafe.Pointer(p.chrome.GetController()), vtPutIsVisible, v); int32(hr) < 0 {
		logging.Warn("app", "", "WebView2 : visibilité de la page (%v) refusée (%#x)", on, uint32(hr))
	}
}

func (p *pageSleep) scheduleSuspend() {
	if p.wv3 == nil {
		return
	}
	p.cancelSuspend()
	gen := p.gen
	p.timer = time.AfterFunc(suspendDelay, func() {
		p.w.Dispatch(func() {
			if p.hidden && gen == p.gen {
				p.suspend()
			}
		})
	})
}

func (p *pageSleep) cancelSuspend() {
	p.gen++
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

func (p *pageSleep) suspend() {
	if p.suspended {
		return
	}
	if hr := comCall(p.wv3, vtTrySuspend, uintptr(unsafe.Pointer(suspendDone))); int32(hr) < 0 {
		logging.Debug("app", "", "suspension de la page refusée (%#x)", uint32(hr))
		return
	}
	p.suspended = true
	logging.Debug("app", "", "suspension de la page demandée")
}

func (p *pageSleep) resume() {
	if !p.suspended {
		return
	}
	p.suspended = false
	if hr := comCall(p.wv3, vtResume); int32(hr) < 0 {
		logging.Warn("app", "", "reprise de la page refusée (%#x)", uint32(hr))
	}
}

// comCall appelle la méthode n° slot de l'objet COM obj et renvoie son HRESULT.
func comCall(obj unsafe.Pointer, slot int, args ...uintptr) uintptr {
	vtbl := *(**[128]uintptr)(obj)
	r, _, _ := syscall.SyscallN(vtbl[slot], append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// suspendDone : ICoreWebView2TrySuspendCompletedHandler, que TrySuspend exige. Variable globale :
// jamais libérée pendant que WebView2 la garde.
var suspendDone = &struct{ vtbl *[4]uintptr }{vtbl: &[4]uintptr{
	windows.NewCallback(func(this, iid, out uintptr) uintptr { // QueryInterface
		*(*uintptr)(*(*unsafe.Pointer)(unsafe.Pointer(&out))) = this // adresse fournie par WebView2
		return 0
	}),
	windows.NewCallback(func(this uintptr) uintptr { return 1 }), // AddRef
	windows.NewCallback(func(this uintptr) uintptr { return 1 }), // Release
	windows.NewCallback(func(this, errorCode, ok uintptr) uintptr { // Invoke
		if ok != 0 {
			logging.Debug("app", "", "page suspendue")
		} else {
			logging.Debug("app", "", "WebView2 n'a pas pu suspendre la page (%#x)", uint32(errorCode))
		}
		return 0
	}),
}}
