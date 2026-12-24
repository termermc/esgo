//go:build js

package kwy

import (
	"context"
	"net/http"
	"syscall/js"
)

const requestHeader = "X-Partial"

var (
	receiving = true // the HTML of the page is not complete
	leaving   bool   // do not handle navigation
	started   bool
)

// Start runs the browser part of Kwy for pages that are HTML. Package build
// generates a program that calls it.
func Start() {
	var observer js.Value
	check := func() {
		receiving = document().Get("readyState").String() == "loading"
		if !started {
			if receiving && document().Call("querySelector", "template[data-end]").IsNull() {
				return
			}
			started = true
			keepClicks()
			sendOnce()
			scan()
			handleNavigation()
		}
		receiveFrames()
		if !receiving {
			observer.Call("disconnect")
		}
	}
	observer = js.Global().Get("MutationObserver").New(js.FuncOf(func(js.Value, []js.Value) any {
		check()
		return nil
	}))
	observer.Call("observe", document(), js.Global().Get("JSON").Call("parse", `{"childList":true,"subtree":true}`))
	listen(document(), "DOMContentLoaded", func(js.Value) { check() })
	check()
}

// receiveFrames shows the frames that the server sent after the page.
func receiveFrames() {
	for again := true; again; {
		again = false
		for _, f := range frames {
			if f.state != "wait" || f.stopped {
				continue
			}
			template := document().Call("querySelector", `template[data-frame="`+f.id+`"]`)
			if !template.IsNull() && (!receiving || !template.Get("nextSibling").IsNull()) {
				f.state, f.loaded = "ok", true
				template.Call("remove")
				if f.latest == 0 { // nothing newer is loading
					f.showHTML(template.Get("content").Get("firstChild"), js.Null())
				}
				again = true // it can have frames too
				break
			}
			if !receiving {
				f.state = "load"
				f.begin()
			}
		}
	}
}

// Run runs an app in the browser. Its routes provide the content of pages and
// frames. If the page's HTML already has content, other paths are requested from
// the server.
func Run(app *App) {
	showFailed = func(f *FrameHandle, src string, err error) {
		f.showNode(app.failed(&Context{Path: src, Framed: true, ctx: context.Background()}, err))
	}
	inPage = func(ctx context.Context, f *FrameHandle, l *load) *result {
		src := l.src
		method, form := l.method, l.body
		for range 10 {
			path, query := split(src)
			r, params := app.find(method, path)
			if r == nil && !whole {
				return nil
			}
			if r != nil && r.inside != "" && f.top && method == http.MethodGet {
				// The page's frame loads the content.
				path, query = r.page(params), ""
			}
			c := &Context{Method: method, Path: path, Framed: !f.top, ctx: ctx, query: parseQuery(query), rawQuery: query, form: values{form}}
			n := app.respond(c)
			if c.redirect == "" {
				if f.top {
					n = app.layout(c, n)
				}
				title := c.Title
				if title == "" {
					title = app.Title
				}
				return &result{src: src, status: c.Status, title: title, node: n}
			}
			src, method, form = c.redirect, http.MethodGet, js.Undefined()
		}
		return &result{src: src, status: http.StatusInternalServerError, node: app.failed(&Context{Path: src, ctx: ctx}, errRedirects)}
	}
	Start()
}

// whole is set if the page came without content, so the app has all routes.
var whole bool

func openPage(url string) {
	leaving = true
	js.Global().Get("location").Call("assign", url)
}

func reloadPage() {
	leaving = true
	js.Global().Get("location").Call("reload")
}

// Navigate goes to another page, as a link does.
func Navigate(url string) { navigate(url, false) }

// ReplaceURL is like Navigate, but the back button skips the current page.
func ReplaceURL(url string) { navigate(url, true) }
