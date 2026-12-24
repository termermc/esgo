// Package app is a site whose pages are static files, except for a part that the
// browser renders with its own routes.
package app

import (
	"context"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

// Pages has the routes that become files.
func Pages() *App {
	a := &App{Title: "Mixed", Layout: func(c *Context, page Node) Node {
		return Group(Header(A(Href("/"), Text("Home")), A(Href("/about"), Text("About")), A(Href("/account"), Text("Account"))), page)
	}}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(H1(Text("Home")), Frame("/visits", InBrowser, Fallback(P(Text("Counting…"))))), nil
	})
	a.Get("/about", func(c *Context) (Node, error) { return Group(H1(Text("About")), Island(Toggle, ToggleProps{})), nil })
	return a
}

var visits int

// Live has the routes that run in the browser.
func Live() *App {
	a := &App{Title: "Mixed", Layout: Pages().Layout}
	a.Get("/visits", func(c *Context) (Node, error) {
		visits++
		return P(ID("visits"), Text("Visit "+strconv.Itoa(visits))), nil
	})
	a.Get("/account", func(c *Context) (Node, error) {
		return Group(H1(Text("Account")), Component(Toggle, ToggleProps{})), nil
	})
	return a
}

type ToggleProps struct{}

func Toggle(h *Handle[ToggleProps]) Render {
	on := false
	return func() Node {
		return Button(Attr("aria-pressed", strconv.FormatBool(on)), On("click", func(ctx context.Context, e dom.Event) {
			on = !on
			h.Update()
		}), Text("Toggle"))
	}
}
