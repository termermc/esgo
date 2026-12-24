//go:build js

package kwy

import (
	"errors"
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// The sheets of package css are links in the head. HTML from a server says which ones it
// needs. Code tells which package it is from when it loads, by adding IDs to a global
// array, and the page's HTML has the sheets of that package. See laterStyles.
//
// Sheets stay until the page is closed, unless there is a new version of one.

// codeStyles is a promise for the sheets of code that has loaded, or undefined if they
// are there. Nothing new renders before.
var codeStyles js.Value

// takeStyles starts loading the sheets of code, also of what ran before.
func takeStyles() {
	need := func(ids string) {
		urls := js.Global().Get("JSON").Call("parse", "{}")
		if s := appScript(document()).Call("getAttribute", "data-sheets"); !s.IsNull() {
			urls = js.Global().Get("JSON").Call("parse", s)
		}
		var list []string
		add := func(id string) {
			if found := urls.Get(id); !found.IsUndefined() {
				list = append(list, meta.As[[]string](found)...)
			}
		}
		for _, id := range strings.Fields(ids) {
			add(id)
		}
		add("") // those of an unknown package, during development
		waiting := loadStyles(list)
		if len(waiting) == 0 {
			return
		}
		before := codeStyles
		var all js.Value
		all = js.ValueOf(meta.Async(func() struct{} {
			await(before)
			awaitStyles(waiting)
			if codeStyles.Equal(all) {
				codeStyles = js.Undefined()
			}
			return struct{}{}
		}))
		codeStyles = all
	}
	early := js.Global().Get("$sheets")
	js.Global().Set("$sheets", meta.Object(map[string]any{"push": js.FuncOf(func(_ js.Value, args []js.Value) any {
		need(args[0].String())
		return nil
	})}))
	if !early.IsUndefined() {
		need(early.Call("join", " ").String())
	}
}

func appScript(doc js.Value) js.Value { return doc.Call("querySelector", "script[data-app]") }

// await waits for a promise, unless it is undefined.
func await(p js.Value) {
	if !p.IsUndefined() {
		meta.Await(meta.As[meta.Promise[js.Value]](p))
	}
}

// awaitStyles waits for what loadStyles returned.
func awaitStyles(list []js.Value) {
	for _, p := range list {
		await(p)
	}
}

// loadStyles adds sheets that the page does not have, and returns promises for those
// that have not loaded yet.
func loadStyles(urls []string) []js.Value {
	var waiting []js.Value
	for _, url := range urls {
		if p := loadStyle(url); !p.IsUndefined() {
			meta.Push(&waiting, p)
		}
	}
	return waiting
}

func loadStyle(url string) js.Value {
	head := document().Get("head")
	links := head.Call("querySelectorAll", "link[data-sheet]")
	old, last := js.Null(), js.Null()
	for i := range links.Length() {
		link := links.Index(i)
		// During development, it can have a query.
		href, _, _ := strings.Cut(link.Call("getAttribute", "href").String(), "?")
		if href == url {
			return link.Get("$loading")
		}
		if sheetOf(href) == sheetOf(url) {
			old = link
		}
		last = link
	}
	link := document().Call("createElement", "link")
	link.Set("rel", "stylesheet")
	link.Call("setAttribute", "data-sheet", "")
	link.Set("href", url)
	loading := js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, args []js.Value) any {
		resolve := args[0]
		done := func() {
			link.Set("$loading", js.Undefined())
			resolve.Invoke()
		}
		listen(link, "load", func(js.Value) {
			if !old.IsNull() {
				old.Call("remove") // only now, so that the page always has one of them
			}
			done()
		})
		listen(link, "error", func(js.Value) {
			link.Call("remove") // whatever needs it next tries again
			logError(errors.New("the style sheet " + url + " did not load"))
			done()
		})
		return nil
	}))
	link.Set("$loading", loading)
	switch {
	case !old.IsNull():
		old.Call("after", link)
	case !last.IsNull():
		last.Call("after", link)
	default:
		head.Call("prepend", link)
	}
	return loading
}

// sheetOf returns the URL of a sheet without its hash.
func sheetOf(url string) string { return url[:strings.LastIndex(url, "-")+1] }

// receiveStyles returns the sheets that a new HTML document needs.
func receiveStyles(doc js.Value) []string {
	if from := appScript(doc); !from.IsNull() {
		own := appScript(document())
		if s := from.Call("getAttribute", "data-sheets"); !s.IsNull() {
			own.Call("setAttribute", "data-sheets", s)
		}
	}
	var urls []string
	links := doc.Call("querySelectorAll", "link[data-sheet]")
	for i := range links.Length() {
		urls = append(urls, links.Index(i).Call("getAttribute", "href").String())
	}
	return urls
}
