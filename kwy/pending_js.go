//go:build js

package kwy

import "syscall/js"

// slowAfter is after how many milliseconds something that loads is slow.
const slowAfter = 400

// showPending marks an element while something loads for it, so that CSS can show
// that. An element can have several loads at once.
func showPending(el js.Value) (done func()) {
	count := func(by int) int {
		n := by
		if old := el.Get("$pending"); exists(old) {
			n += old.Int()
		}
		el.Set("$pending", n)
		return n
	}
	count(1)
	el.Call("setAttribute", "data-pending", "")
	timer := js.Global().Call("setTimeout", js.FuncOf(func(js.Value, []js.Value) any {
		el.Call("setAttribute", "data-slow", "")
		return nil
	}), slowAfter)
	return func() {
		js.Global().Call("clearTimeout", timer)
		if count(-1) == 0 {
			el.Call("removeAttribute", "data-pending")
			el.Call("removeAttribute", "data-slow")
		}
	}
}

// ownAttr reports whether the browser part of Kwy sets an attribute, so new HTML
// must not remove it.
func ownAttr(name string) bool {
	return name == "data-pending" || name == "data-slow"
}

// showUnsent shows or hides what a form has for when it could not be sent.
func showUnsent(form js.Value, unsent bool) {
	list := form.Call("querySelectorAll", "[data-unsent]")
	for i := range list.Length() {
		list.Index(i).Set("hidden", !unsent)
	}
}

// sendOnce ignores a form that is being sent already.
func sendOnce() {
	document().Call("addEventListener", "submit", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if exists(args[0].Get("target").Get("$sending")) {
			args[0].Call("preventDefault")
			args[0].Call("stopImmediatePropagation")
		}
		return nil
	}), true)
}
