//go:build js

package kwy

import (
	"errors"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// protect runs f, and reports whether it did not panic. Going through a promise
// keeps the stack trace, which recover does not.
func protect(f func()) (ok bool) {
	reportFailure(js.Global().Get("Promise").New(js.FuncOf(func(js.Value, []js.Value) any {
		f()
		ok = true
		return nil
	})))
	return ok
}

// reportFailure reports the error of a promise, if it fails.
func reportFailure(promise js.Value) {
	promise.Call("catch", js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		if exists(e) && exists(e.Get("value")) {
			if err, ok := meta.As[any](e.Get("value")).(error); ok {
				e.Set("message", "panic: "+err.Error())
			}
		}
		reportValue(e)
		return nil
	}))
}

// reportValue sends an error to the console, and to listeners for the window's
// error event.
func reportValue(e js.Value) { js.Global().Call("reportError", e) }

func logError(err error) {
	e := js.ValueOf(err)
	class := js.Global().Get("Error")
	if !e.InstanceOf(class) {
		e = class.New(err.Error())
	}
	reportValue(e)
}

// panicked returns the error for a recovered value.
func panicked(v any) error {
	switch v := v.(type) {
	case error:
		return v
	case string:
		return errors.New("panic: " + v)
	}
	return errors.New("panic")
}
