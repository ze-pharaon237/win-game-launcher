package app

import (
	"fmt"
	"reflect"
	"strings"

	"gamelauncher/internal/logging"
)

var errorType = reflect.TypeOf((*error)(nil)).Elem()

// logBinding enveloppe fn, une fonction appelée par la page sous le nom name, pour le journal :
// chaque appel est noté au niveau debug, et une erreur renvoyée à la page (affichée dans un
// bandeau) au niveau error. Une panique est rattrapée : notée avec sa pile, elle revient à la
// page comme une erreur au lieu de fermer l'appli (go-webview2 ne la rattrape pas). La
// fonction renvoyée a le même type que fn.
func logBinding(name string, fn any) (any, error) {
	v := reflect.ValueOf(fn)
	t := v.Type()
	if t.Kind() != reflect.Func {
		return nil, fmt.Errorf("%s n'est pas une fonction", name)
	}
	returnsErr := t.NumOut() > 0 && t.Out(t.NumOut()-1) == errorType
	wrapped := reflect.MakeFunc(t, func(args []reflect.Value) (out []reflect.Value) {
		logging.Debug("ui", "", "appel de %s", name)
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			logging.Panic("ui", fmt.Sprintf("%s : %v", name, r))
			if !returnsErr {
				panic(r) // pas d'erreur à renvoyer : le crash est écrit dans le journal
			}
			out = make([]reflect.Value, t.NumOut())
			for i := range out {
				out[i] = reflect.Zero(t.Out(i))
			}
			err := reflect.New(errorType).Elem()
			err.Set(reflect.ValueOf(fmt.Errorf("erreur interne (%s), détails dans le journal", name)))
			out[len(out)-1] = err
		}()
		if t.IsVariadic() {
			out = v.CallSlice(args)
		} else {
			out = v.Call(args)
		}
		if returnsErr {
			if err := out[len(out)-1]; !err.IsNil() {
				logging.Error("ui", "", "%s : %v", name, err.Interface())
			}
		}
		return out
	})
	return wrapped.Interface(), nil
}

// pageLog écrit dans le journal un message de la page : erreur JavaScript, promesse rejetée
// sans traitement, console.error ou console.warn (voir le début du script de index.html).
func pageLog(level, msg string) {
	msg = strings.TrimSpace(msg)
	if len(msg) > 4000 {
		msg = msg[:4000] + "…"
	}
	switch level {
	case "error":
		logging.Error("page", "", "%s", msg)
	case "warn":
		logging.Warn("page", "", "%s", msg)
	case "debug":
		logging.Debug("page", "", "%s", msg)
	default:
		logging.Info("page", "", "%s", msg)
	}
}
