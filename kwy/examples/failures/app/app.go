// Package app is a site where things go wrong, for the tests.
package app

import (
	"errors"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/failures/islands"
)

func New() *App {
	sent, loads := 0, 0
	a := &App{Title: "Failures", OnError: func(error) {}, Failed: func(c *Context, err error) Node { return P(ID("failed"), Text("Failed")) }}
	form := func(id, action string, items ...Item) Node {
		return Form(append(items, ID(id), Attr("method", "post"), Attr("action", action),
			Input(Attr("name", "text")), Button(Text("Send")),
			Unsent(Text("Not sent. Try again.")))...)
	}
	list := func() Node {
		return Group(P(ID("sent"), Text("Sent "+strconv.Itoa(sent))), form("inside", "/list", Target("list")))
	}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(H1(Text("Home")),
			Island(islands.Fragile, islands.FragileProps{}),
			Frame("/list", Named("list")),
			form("whole", "/send"),
			Div(Attr("style", "height: 300vh")),
			A(ID("away"), Href("/other"), Text("Other")),
			Frame("/late", Named("late"), Lazy, Fallback(P(ID("loading"), Text("Loading…"))))), nil
	})
	a.Get("/other", func(c *Context) (Node, error) { return H1(Text("Other")), nil })
	a.Get("/late", func(c *Context) (Node, error) { loads++; return P(ID("late"), Text("Late "+strconv.Itoa(loads))), nil })
	a.Get("/list", func(c *Context) (Node, error) { return list(), nil })
	a.Post("/list", func(c *Context) (Node, error) {
		if c.Form("text") == "fail" {
			return Node{}, errors.New("no")
		}
		sent++
		c.Redirect("/list")
		return Node{}, nil
	})
	a.Post("/send", func(c *Context) (Node, error) {
		sent++
		c.Redirect("/other")
		return Node{}, nil
	})
	return a
}
