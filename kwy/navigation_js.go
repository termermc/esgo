//go:build js

package kwy

import (
	"errors"
	"net/http"
	"syscall/js"
	"time"

	"pkg.termer.net/esgo/meta"
	//js:dynamic
	"pkg.termer.net/kwy/internal/history"
)

var handling bool // package history has loaded and started

var errRedirects = errors.New("too many redirects")

// hasNavigation reports whether the browser has the Navigation API. The first
// versions of it could not tell which link or form a navigation came from, so they
// do not count.
func hasNavigation() bool {
	event := js.Global().Get("NavigateEvent")
	return exists(js.Global().Get("navigation")) && exists(event) &&
		js.Global().Get("Object").Call("hasOwn", event.Get("prototype"), "sourceElement").Bool()
}

// goTo makes the browser go to a URL, with a new history entry or instead of the current
// one. Everything that goes to a URL uses it, because it has to say which. Otherwise,
// browsers replace the entry if the page is still loading and the user's last click was
// a few seconds ago, so the back button would skip the page.
func goTo(url string, replace bool) {
	location := js.Global().Get("location")
	navigation := js.Global().Get("navigation")
	if !exists(navigation) {
		how := "assign" // these browsers have no way to say it
		if replace {
			how = "replace"
		}
		location.Call(how, url)
		return
	}
	mode := "push"
	if replace || resolve(url, document().Get("baseURI").String()).Get("href").Equal(location.Get("href")) {
		mode = "replace" // as links to the same address do
	}
	result := navigation.Call("navigate", url, meta.Object(map[string]string{"history": mode}))
	// A newer navigation makes these fail, which is not a problem.
	ignore := js.FuncOf(func(js.Value, []js.Value) any { return nil })
	result.Get("committed").Call("catch", ignore)
	result.Get("finished").Call("catch", ignore)
}

// navigate goes to a URL like a link does. If it is a page of the site, Kwy loads it.
func navigate(url string, replace bool) {
	if isScript(url) {
		logError(errScript)
		return
	}
	if !hasNavigation() {
		go func() {
			err := meta.Dyn(func() {
				if handling { // otherwise the page did not start yet
					history.GoTo(url, replace)
				} else {
					openPage(url, replace)
				}
			})
			if err != nil {
				openPage(url, replace)
			}
		}()
		return
	}
	goTo(url, replace)
}

// showAddress changes the address to that of a page that is already shown.
func showAddress(src string, push bool) {
	if handling {
		err := meta.Dyn(func() { history.Shown(src, push) })
		if err != nil {
			logError(err)
		}
		return
	}
	method := "replaceState"
	if push && hasNavigation() {
		method = "pushState"
	}
	leaving = true
	js.Global().Get("history").Call(method, js.Null(), "", src)
	leaving = false
}

// visit is a navigation that Kwy does instead of the browser.
type visit struct {
	f    *FrameHandle
	l    *load
	form js.Value // or null
	el   js.Value // the link or form, or null
	from string   // the address before it
	// failed is set if the page did not change, so the address must not either.
	failed bool
	// redirected changes the address, if the visit is still the latest one.
	redirected func(src string)
}

// newVisit returns the visit for a navigation, or nil if the browser must do it.
// src is a path with its query. source is a link, a form, or a button of a form, if there is one. data is a
// FormData if the method is POST.
func newVisit(src string, source, data js.Value) *visit {
	v := &visit{f: page, l: &load{method: http.MethodGet, src: src}, form: js.Null(), el: js.Null(), from: address()}
	if exists(source) {
		if owner := source.Get("form"); exists(owner) {
			v.form = owner
		} else if source.Get("localName").String() == "form" {
			v.form = source
		}
		el := source
		if exists(v.form) {
			el = v.form
		}
		v.el = el
		if el.Call("hasAttribute", "data-full-load").Bool() {
			return nil
		}
		if name := el.Call("getAttribute", "data-frame-target"); !name.IsNull() {
			if name.String() == "" {
				v.f = enclosing(el)
			} else {
				v.f = FrameNamed(name.String())
			}
			if v.f == nil {
				return nil
			}
			if other := el.Call("getAttribute", "data-frame-src"); !other.IsNull() {
				v.l.src = other.String()
			}
		}
	}
	if exists(data) {
		v.l.method = http.MethodPost
		v.l.body = data
		v.l.multipart = exists(v.form) && v.form.Get("enctype").String() == "multipart/form-data"
	}
	v.l.visit, v.l.push = true, v.keepsAddress()
	return v
}

// keepsAddress reports whether the visit is not a navigation for the user, because
// it only changes a part of the page.
func (v *visit) keepsAddress() bool { return !v.f.top && v.l.method == http.MethodPost }

func address() string {
	location := js.Global().Get("location")
	return pathOf(location) + location.Get("hash").String()
}

func pathOf(url js.Value) string {
	return url.Get("pathname").String() + url.Get("search").String()
}

// handleNavigation makes links and forms load pages without starting over.
func handleNavigation() {
	if !hasNavigation() {
		// Until this has loaded, or if it does not, the browser loads pages fully.
		go func() {
			err := meta.Dyn(func() {
				history.Handle(&history.Options{Open: openPage, GoTo: goTo, NewVisit: func(src string, source, data js.Value) *history.Visit {
					v := newVisit(src, source, data)
					if v == nil {
						return nil
					}
					return &history.Visit{WholePage: v.f.top, KeepsAddress: v.keepsAddress(), Follow: func(redirected func(string)) bool {
						v.redirected = redirected
						return v.follow()
					}}
				}})
				handling = true
			})
			if err != nil {
				logError(err)
			}
		}()
		return
	}
	listen(js.Global().Get("navigation"), "navigate", func(e js.Value) {
		if leaving || !e.Get("canIntercept").Bool() || e.Get("hashChange").Bool() || !e.Get("downloadRequest").IsNull() || e.Get("navigationType").String() == "reload" {
			return
		}
		v := newVisit(pathOf(js.Global().Get("URL").New(e.Get("destination").Get("url"))), e.Get("sourceElement"), e.Get("formData"))
		if v == nil {
			return
		}
		if v.keepsAddress() {
			e.Call("preventDefault")
			go v.follow()
			return
		}
		v.redirected = func(src string) {
			if !e.Get("signal").Get("aborted").Bool() {
				src, hash := cutHash(src, "")
				if v.failed {
					src, hash = src+hash, "" // nothing changed, also not the scroll position
				} else if hash == "" {
					e.Call("scroll")
				}
				leaving = true
				js.Global().Get("history").Call("replaceState", js.Null(), "", src)
				leaving = false
				if hash != "" {
					// The browser scrolls there, and :target in CSS matches the element.
					js.Global().Get("location").Call("replace", hash)
				}
			}
		}
		options := map[string]any{"handler": js.FuncOf(func(js.Value, []js.Value) any {
			return js.ValueOf(meta.Async(func() struct{} {
				focused := document().Get("activeElement")
				if !v.follow() && v.failed {
					// The browser moves the focus soon, but the user has to try again.
					time.AfterFunc(0, func() {
						if exists(focused) && focused.Get("isConnected").Bool() {
							focused.Call("focus", js.Global().Get("JSON").Call("parse", `{"preventScroll":true}`))
						}
					})
					panic("the page did not load") // or it would scroll to the top
				}
				return struct{}{}
			}))
		})}
		if !v.f.top {
			options["scroll"] = "manual"
			options["focusReset"] = "manual"
		}
		e.Call("intercept", meta.Object(options))
	})
}

// follow loads the content for a visit. It reports whether it is on the page.
func (v *visit) follow() (ok bool) {
	defer func() {
		// The browser would only cancel the navigation, without saying why.
		if p := recover(); p != nil {
			logError(panicked(p))
		}
	}()
	received := false
	defer showPending(document().Get("documentElement"))()
	if !v.el.IsNull() {
		defer showPending(v.el)()
	}
	sends := v.l.method != http.MethodGet && exists(v.form)
	if sends {
		v.form.Set("$sending", true)
		showUnsent(v.form, false)
		defer func() {
			v.form.Set("$sending", js.Undefined())
			if received {
				send(v.form, "sent")
			} else {
				send(v.form, "unsent")
			}
		}()
	}
	res, err := v.f.load(v.l)
	received = v.l.next != "" // it was handled, and only what follows can have failed
	if errors.Is(err, errReplaced) {
		return false
	}
	if err != nil {
		logError(err)
		if v.f.top && (v.l.method == http.MethodGet || received) {
			src := v.l.src
			if received {
				src = v.l.next
			}
			loadPage(src) // the browser explains the problem
			return false
		}
		// Nothing changed. The user decides whether to send a form again, because the
		// server may have received it.
		v.failed = true
		if sends && !received {
			showUnsent(v.form, true)
		}
		if !v.keepsAddress() {
			v.redirected(v.from)
		}
		return false
	}
	received = true
	if v.l.method != http.MethodGet && res.status < 400 && (res.status != http.StatusNoContent || res.leave != "") && exists(v.form) && v.form.Get("isConnected").Bool() {
		v.form.Call("reset")
	}
	if res.leave != "" {
		return false // another navigation has started
	}
	if unchanged(res.status) {
		v.failed = true
		if !v.keepsAddress() {
			v.redirected(v.from)
		}
		return false
	}
	if sends && res.status >= 400 {
		if el := v.form.Call("querySelector", "[aria-invalid=true]"); !el.IsNull() {
			el.Call("focus")
		}
	}
	if v.f.top && (res.src != v.l.src || res.hash != "") || res.whole && !v.keepsAddress() {
		v.redirected(res.src + res.hash)
	}
	return true
}

func exists(v js.Value) bool { return !v.IsUndefined() && !v.IsNull() }
