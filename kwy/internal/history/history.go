//go:build js

//js:dynamic
package history

import (
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// Visit is a navigation that Kwy does instead of the browser.
type Visit struct {
	WholePage bool
	// KeepsAddress is set if this is not a navigation for the user.
	KeepsAddress bool
	Follow       Follow
}

// Follow shows the content for a visit, and reports whether it is on the page. It
// calls redirected if the content is from another address.
//
//js:async
type Follow func(redirected func(src string)) bool

// Options connects this package to Kwy, which it cannot import.
type Options struct {
	// NewVisit returns the visit for a navigation, or nil if the browser must do it.
	NewVisit func(url, source, data js.Value) *Visit
	// Open loads a page fully.
	Open func(url string)
}

var kwy *Options

type position struct{ x, y float64 }

var (
	address   string // the path and query of the page's URL
	entry     int    // the current history entry
	lastEntry int
	positions = map[int]*position{} // of entries that are not current
)

func entries() js.Value { return js.Global().Get("history") }

func currentURL() js.Value {
	return js.Global().Get("URL").New(js.Global().Get("location").Get("href"))
}

// Handle makes links and forms load pages without starting over.
func Handle(o *Options) {
	kwy = o
	// The browser restores scroll positions before the content is there. It still
	// has to do it when the page loads fully.
	entries().Set("scrollRestoration", "manual")
	listen(js.Global(), "pagehide", func(js.Value) { entries().Set("scrollRestoration", "auto") })
	listen(js.Global(), "pageshow", func(js.Value) { entries().Set("scrollRestoration", "manual") })
	address = pathOf(currentURL())
	// Entries from before a full load keep their numbers.
	lastEntry = js.Global().Get("Date").Call("now").Int()
	nameEntry()

	listen(document(), "click", func(e js.Value) {
		if e.Get("defaultPrevented").Bool() || e.Get("button").Int() != 0 || e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool() || e.Get("shiftKey").Bool() || e.Get("altKey").Bool() {
			return
		}
		link := e.Get("target").Call("closest", "a[href], area[href]")
		if link.IsNull() || link.Call("hasAttribute", "download").Bool() || !isOwnTarget(link.Call("getAttribute", "target")) {
			return
		}
		url := resolve(link.Call("getAttribute", "href"))
		if url.IsNull() {
			return
		}
		if url.Get("hash").String() != "" && pathOf(url) == address {
			savePosition() // the browser scrolls to the element
			return
		}
		if v := kwy.NewVisit(url, link, js.Null()); v != nil {
			e.Call("preventDefault")
			begin(v, url, false)
		}
	})
	listen(document(), "submit", func(e js.Value) {
		if e.Get("defaultPrevented").Bool() {
			return
		}
		form, button := e.Get("target"), e.Get("submitter")
		// A button can replace these attributes of its form.
		attribute := func(name string) js.Value {
			if exists(button) && button.Call("hasAttribute", "form"+name).Bool() {
				return button.Call("getAttribute", "form"+name)
			}
			return form.Call("getAttribute", name)
		}
		method := "get"
		if m := attribute("method"); !m.IsNull() {
			method = m.Call("toLowerCase").String()
		}
		url := resolve(attribute("action"))
		if url.IsNull() || method == "dialog" || !isOwnTarget(attribute("target")) {
			return
		}
		data := js.Global().Get("FormData").New(form)
		if exists(button) && button.Get("name").String() != "" {
			data.Call("append", button.Get("name"), button.Get("value"))
		}
		body := data
		if method != "post" {
			body = js.Null()
			url.Set("search", js.Global().Get("URLSearchParams").New(data).Call("toString"))
		}
		if v := kwy.NewVisit(url, form, body); v != nil {
			e.Call("preventDefault")
			begin(v, url, false)
		}
	})
	listen(js.Global(), "popstate", func(js.Value) {
		state := entries().Get("state")
		if !exists(state) || !exists(state.Get("entry")) {
			nameEntry() // a link to an element on the same page
			return
		}
		savePosition()
		entry = state.Get("entry").Int()
		url := currentURL()
		if pathOf(url) == address {
			restorePosition(url)
			return
		}
		address = pathOf(url)
		run(kwy.NewVisit(url, js.Null(), js.Null()), url)
	})
}

func isOwnTarget(target js.Value) bool {
	return target.IsNull() || target.String() == "" || target.String() == "_self"
}

// resolve returns the URL that an attribute refers to, or null if it is on another
// site or not valid. Without the attribute, it is the page's own URL.
func resolve(value js.Value) (url js.Value) {
	defer func() {
		if recover() != nil {
			url = js.Null()
		}
	}()
	if value.IsNull() || value.String() == "" {
		url = currentURL()
		url.Set("hash", "")
		return url
	}
	url = js.Global().Get("URL").New(value, document().Get("baseURI"))
	if !url.Get("origin").Equal(js.Global().Get("location").Get("origin")) {
		return js.Null()
	}
	return url
}

// nameEntry gives the current history entry a new number.
func nameEntry() {
	lastEntry++
	entry = lastEntry
	setEntry("replaceState", js.Global().Get("location").Get("href").String())
}

func setEntry(method, url string) {
	entries().Call(method, meta.Object(map[string]int{"entry": entry}), "", url)
}

func savePosition() {
	positions[entry] = &position{js.Global().Get("scrollX").Float(), js.Global().Get("scrollY").Float()}
}

func restorePosition(url js.Value) {
	if p := positions[entry]; p != nil {
		js.Global().Call("scrollTo", p.x, p.y)
		return
	}
	if hash := url.Get("hash").String(); hash != "" {
		if el := document().Call("getElementById", js.Global().Call("decodeURIComponent", hash[1:])); !el.IsNull() {
			el.Call("scrollIntoView")
			return
		}
	}
	js.Global().Call("scrollTo", 0, 0)
}

// GoTo is kwy.Navigate and kwy.ReplaceURL.
func GoTo(to string, replace bool) {
	url := resolve(js.ValueOf(to))
	if url.IsNull() {
		kwy.Open(to)
		return
	}
	if url.Get("hash").String() != "" && pathOf(url) == address {
		savePosition()
		if replace {
			js.Global().Get("location").Call("replace", to)
		} else {
			js.Global().Get("location").Call("assign", to)
		}
		return
	}
	begin(kwy.NewVisit(url, js.Null(), js.Null()), url, replace)
}

// begin changes the address, and starts the visit.
func begin(v *Visit, url js.Value, replace bool) {
	if v.KeepsAddress {
		go v.Follow(func(string) {})
		return
	}
	savePosition()
	lastEntry++
	entry = lastEntry
	method := "pushState"
	if replace || url.Get("href").Equal(js.Global().Get("location").Get("href")) {
		method = "replaceState"
	}
	setEntry(method, url.Get("href").String())
	address = pathOf(url)
	run(v, url)
}

// run loads the content for the current history entry.
func run(v *Visit, url js.Value) {
	this := entry
	redirected := func(src string) {
		if entry == this {
			address, _, _ = strings.Cut(src, "#")
			setEntry("replaceState", src)
		}
	}
	focused := document().Get("activeElement")
	go func() {
		if !v.Follow(redirected) || !v.WholePage || entry != this {
			return
		}
		restorePosition(url)
		// Start from the top of the page for the keyboard too, unless a component
		// has moved the focus.
		if now := document().Get("activeElement"); now.Equal(focused) || now.Equal(document().Get("body")) {
			if exists(now) {
				now.Call("blur")
			}
			if el := document().Call("querySelector", "[autofocus]"); !el.IsNull() {
				el.Call("focus")
			}
		}
	}()
}

func pathOf(url js.Value) string {
	return url.Get("pathname").String() + url.Get("search").String()
}

func listen(target js.Value, name string, f func(e js.Value)) {
	target.Call("addEventListener", name, js.FuncOf(func(_ js.Value, args []js.Value) any {
		f(args[0])
		return nil
	}))
}

func exists(v js.Value) bool { return !v.IsUndefined() && !v.IsNull() }

func document() js.Value { return js.Global().Get("document") }
