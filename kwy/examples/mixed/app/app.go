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
	a.Get("/about", func(c *Context) (Node, error) {
		c.Head = []Node{El("meta", Attr("name", "description"), Attr("content", "About"))}
		return Group(H1(Text("About")), Island(Toggle, ToggleProps{}), part()), nil
	})
	return a
}

func part() Node {
	return Group(Div(Attr("style", "height: 200vh")), P(ID("part"), Text("Part")), Div(Attr("style", "height: 200vh")))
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
		c.Head = []Node{El("meta", Attr("name", "description"), Attr("content", "Account"))}
		return Group(H1(Text("Account")), Component(Toggle, ToggleProps{}), part()), nil
	})
	// These redirect to a page that is only a file.
	toAbout := func(c *Context) (Node, error) { c.Redirect("/about/"); return Node{}, nil }
	a.Get("/old", toAbout)
	a.Get("/old-part", func(c *Context) (Node, error) { c.Redirect("/about/#part"); return Node{}, nil })
	a.Get("/account-part", func(c *Context) (Node, error) { c.Redirect("/account#part"); return Node{}, nil })
	a.Get("/framed", func(c *Context) (Node, error) { return Div(ID("framed"), Frame("/old", Named("old"))), nil })
	a.Get("/form", func(c *Context) (Node, error) {
		form := func(id string, items ...Item) Node {
			return Form(append(items, ID(id), Attr("method", "post"), Attr("action", "/save"), Button(Text("Save")), Unsent(Text("Not sent.")))...)
		}
		return Group(H1(Text("Form")), P(ID("saved"), Text(strconv.Itoa(saved))), form("page"), form("inside", Target("box")), Frame("/visits", Named("box"))), nil
	})
	a.Post("/save", func(c *Context) (Node, error) { saved++; return toAbout(c) })
	return a
}

var saved int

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
