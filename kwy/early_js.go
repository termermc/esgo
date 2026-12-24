//go:build js

package kwy

import (
	"syscall/js"
)

// Before an island has started, it is only HTML. This file keeps what the user does
// with it until then.

// keepClicks remembers clicks on the buttons of islands that did not start yet, and
// starts loading their code. Clicks that do something in HTML are left alone.
func keepClicks() {
	document().Call("addEventListener", "click", js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		if !isElement(e.Get("target")) {
			return nil
		}
		el := e.Get("target").Call("closest", "a,button,input,label,select,summary,textarea,[role=button]")
		if el.IsNull() || !el.Call("matches", "button:not([popovertarget],[commandfor]),[role=button]:not(a,input,label,select,summary,textarea)").Bool() {
			return nil
		}
		if exists(el.Get("form")) && el.Get("type").String() != "button" {
			return nil // it sends or resets the form
		}
		if is := islandAround(el); is != nil && is.root == nil {
			// Others will see the click that comes later.
			e.Call("stopImmediatePropagation")
			is.clicks = append(is.clicks, el)
			is.load()
		}
		return nil
	}), true)
}

// islandAround returns the island whose component rendered an element, or nil.
func islandAround(n js.Value) *IslandRoot {
	for ; !n.IsNull(); n = n.Get("parentNode") {
		depth := 0
		for s := n.Get("previousSibling"); !s.IsNull(); s = s.Get("previousSibling") {
			if !isComment(s) {
				continue
			}
			data := s.Get("data").String()
			if data == "]" {
				depth++
			} else if isMark(data) {
				if depth == 0 {
					if is := s.Get("$part"); marked(s, "i") && !is.IsUndefined() {
						return asIsland(is)
					}
					return nil // content of a frame or slot
				}
				depth--
			}
		}
	}
	return nil
}

// edited has inputs that the user changed before their island started.
var edited []js.Value

// noteEdit adds an input to edited if it is not as its HTML says.
func noteEdit(el js.Value) {
	template := document().Call("createElement", "template")
	template.Set("innerHTML", el.Get("outerHTML"))
	fresh := template.Get("content").Get("firstChild")
	changed := false
	if options := el.Get("options"); exists(options) {
		for i := range options.Length() {
			if !options.Index(i).Get("selected").Equal(fresh.Get("options").Index(i).Get("selected")) {
				changed = true
			}
		}
	} else if el.Call("matches", "[type=checkbox],[type=radio]").Bool() {
		changed = !el.Get("checked").Equal(fresh.Get("checked"))
		if el.Get("type").String() == "radio" && !el.Get("checked").Bool() {
			changed = false // only the one that was chosen has events
		}
	} else {
		changed = !el.Get("value").Equal(fresh.Get("value"))
	}
	if changed {
		edited = append(edited, el)
	}
}

// catchUp tells the components of an island that just started what happened before.
func (is *IslandRoot) catchUp() {
	list := edited
	edited = nil
	for _, el := range list {
		send(el, "input")
		// The browser sends this itself once the user leaves a text input.
		if !el.Equal(document().Get("activeElement")) || !el.Call("matches", ":read-write").Bool() {
			send(el, "change")
		}
	}
	clicks := is.clicks
	is.clicks = nil
	for _, el := range clicks {
		// Each is a task of its own, so that the page changes between them.
		js.Global().Call("setTimeout", js.FuncOf(func(js.Value, []js.Value) any {
			if el.Get("isConnected").Bool() {
				el.Call("click")
			}
			return nil
		}))
	}
}

func send(el js.Value, name string) {
	el.Call("dispatchEvent", js.Global().Get("Event").New(name, js.Global().Get("JSON").Call("parse", `{"bubbles":true}`)))
}
