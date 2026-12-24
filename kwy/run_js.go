//go:build js

package kwy

import (
	"context"
	"net/http"
	"strconv"
	"strings"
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
	takeStyles()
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
			template := f.template()
			if !template.IsNull() && (!receiving || !template.Get("nextSibling").IsNull()) {
				f.state = "ok"
				template.Call("remove")
				var waiting []js.Value
				if s := template.Call("getAttribute", "data-styles"); !s.IsNull() {
					waiting = loadStyles(strings.Fields(s.String()))
				}
				show := func() {
					if f.latest == 0 && !f.stopped { // nothing newer is loading
						f.receiveLate(template)
					}
				}
				if len(waiting) == 0 {
					show()
				} else {
					go func() {
						awaitStyles(waiting)
						show()
						receiveFrames()
					}()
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

// receiveLate takes the content from a template that followed the page.
func (f *FrameHandle) receiveLate(template js.Value) {
	if to := template.Call("getAttribute", "data-location"); !to.IsNull() {
		url := resolve(to.String(), js.Global().Get("location").Get("href").String()).Get("href").String()
		if err := leave(url, &load{src: f.src}); err != nil {
			logError(err)
		}
		return
	}
	status := http.StatusOK
	if s := template.Call("getAttribute", "data-status"); !s.IsNull() {
		status, _ = strconv.Atoi(s.String())
	}
	f.arrived(status)
	if !unchanged(status) {
		f.showHTML(template.Get("content").Get("firstChild"), js.Null())
	}
}

// Run runs an app in the browser. Its routes provide the content of pages and
// frames. If the page's HTML already has content, other paths are requested from
// the server.
//
// Run calls create to get the app. During development, it does so again whenever code
// changes, so state that must stay belongs outside of create.
func Run(create func() *App) {
	app := create()
	recreate = func() { app = create() }
	showFailed = func(f *FrameHandle, src string, err error) {
		f.showNode(app.failed(&Context{Path: src, Framed: true, ctx: context.Background()}, err))
	}
	inPage = func(ctx context.Context, f *FrameHandle, l *load) *result {
		src := l.src
		method, form, hash := l.method, l.body, ""
		for range 10 {
			path, query := split(src)
			r, params := app.find(method, path)
			if r == nil && !whole {
				if src != l.src || method != l.method {
					l.next = src + hash
				}
				return nil
			}
			if r != nil && r.inside != "" && f.top && method == http.MethodGet {
				// The page's frame loads the content.
				path, query = r.page(params), ""
			}
			c := &Context{Method: method, Path: path, Framed: !f.top, ctx: ctx, rawQuery: query, form: values{form}}
			n := app.respond(c)
			if to := c.redirect; to != "" && (external(to) || c.whole && !f.top) {
				return &result{src: src, leave: resolve(to, js.Global().Get("location").Get("origin").String()+src).Get("href").String()}
			}
			if c.redirect == "" {
				if c.whole {
					c.Framed = false
				}
				if f.top || c.whole {
					n = app.layout(c, n)
				}
				title := c.Title
				if title == "" {
					title = app.Title
				}
				return &result{src: src, hash: hash, status: c.Status, title: title, head: c.Head, node: n, whole: c.whole, sent: method != http.MethodGet}
			}
			src, hash = cutHash(c.redirect, hash)
			method, form = http.MethodGet, js.Undefined()
		}
		return &result{src: src, status: http.StatusInternalServerError, node: app.failed(&Context{Path: src, ctx: ctx}, errRedirects)}
	}
	Start()
}

// whole is set if the page came without content, so the app has all routes.
var whole bool

// openPage loads a page fully.
func openPage(url string, replace bool) {
	leaving = true
	goTo(url, replace)
}

// loadPage is like openPage, but also loads a page that is already open if the URL has a
// fragment. A browser would only scroll there.
func loadPage(url string) {
	location := js.Global().Get("location")
	same := strings.Contains(url, "#") && pathOf(resolve(url, location.Get("href").String())) == pathOf(location)
	openPage(url, false)
	if same {
		reloadPage()
	}
}

func reloadPage() {
	leaving = true
	js.Global().Get("location").Call("reload")
}

// Navigate goes to another page, as a link does.
func Navigate(url string) { navigate(url, false) }

// ReplaceURL is like Navigate, but the back button skips the current page.
func ReplaceURL(url string) { navigate(url, true) }
