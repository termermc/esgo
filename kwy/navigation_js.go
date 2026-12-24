//go:build js

package kwy

import (
	"errors"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

var errRedirects = errors.New("kwy: too many redirects")

func navigate(url, history string) {
	if nav := js.Global().Get("navigation"); !nav.IsUndefined() {
		result := nav.Call("navigate", url, meta.Object(map[string]string{"history": history}))
		// A newer navigation makes these fail, which is not a problem.
		ignore := js.FuncOf(func(js.Value, []js.Value) any { return nil })
		result.Get("committed").Call("catch", ignore)
		result.Get("finished").Call("catch", ignore)
	} else {
		openPage(url)
	}
}

// handleNavigation makes links and forms load pages without starting over. In
// browsers without the Navigation API, they work as if Kwy was not there.
func handleNavigation() {
	nav := js.Global().Get("navigation")
	if nav.IsUndefined() {
		return
	}
	listen(nav, "navigate", func(e js.Value) {
		if leaving || !e.Get("canIntercept").Bool() || e.Get("hashChange").Bool() || !e.Get("downloadRequest").IsNull() || e.Get("navigationType").String() == "reload" {
			return
		}
		url := js.Global().Get("URL").New(e.Get("destination").Get("url"))
		l := &load{method: "GET", src: url.Get("pathname").String() + url.Get("search").String()}
		f := page
		// The element is a link, form, or submit button.
		el := e.Get("sourceElement")
		form := js.Null()
		if exists(el) {
			if owner := el.Get("form"); exists(owner) {
				form = owner
			} else if el.Get("localName").String() == "form" {
				form = el
			}
			if exists(form) {
				el = form
			}
			if el.Call("hasAttribute", "data-kwy-document").Bool() {
				return
			}
			if name := el.Call("getAttribute", "data-kwy-target"); !name.IsNull() {
				f = FrameNamed(name.String())
				if f == nil {
					return
				}
				if src := el.Call("getAttribute", "data-kwy-src"); !src.IsNull() {
					l.src = src.String()
				}
			}
		}
		if data := e.Get("formData"); exists(data) {
			l.method = "POST"
			l.body = data
			l.multipart = exists(form) && form.Get("enctype").String() == "multipart/form-data"
		}
		if !f.top && l.method == "POST" {
			// The page stays the same, so this must not change the address bar.
			e.Call("preventDefault")
			go follow(f, l, e, form)
			return
		}
		options := map[string]any{"handler": js.FuncOf(func(js.Value, []js.Value) any {
			return js.ValueOf(meta.Async(func() struct{} {
				follow(f, l, e, form)
				return struct{}{}
			}))
		})}
		if !f.top {
			options["scroll"] = "manual"
			options["focusReset"] = "manual"
		}
		e.Call("intercept", meta.Object(options))
	})
}

// follow loads the content for a navigation.
func follow(f *FrameHandle, l *load, e, form js.Value) {
	defer func() {
		// The browser would only cancel the navigation, without saying why.
		if v := recover(); v != nil {
			err, ok := v.(error)
			if !ok {
				err = errors.New("kwy: panic during navigation")
			}
			logError(err)
		}
	}()
	res, err := f.load(l)
	if err == errReplaced {
		return
	}
	if err != nil {
		logError(err)
		if f.top && l.method == "GET" {
			openPage(l.src) // the browser explains the problem
		}
		return
	}
	if l.method != "GET" && res.status < 400 && exists(form) && form.Get("isConnected").Bool() {
		form.Call("reset")
	}
	if f.top && res.src != l.src && !e.Get("signal").Get("aborted").Bool() {
		e.Call("scroll")
		leaving = true
		js.Global().Get("history").Call("replaceState", js.Null(), "", res.src)
		leaving = false
	}
}

func exists(v js.Value) bool { return !v.IsUndefined() && !v.IsNull() }
