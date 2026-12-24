// Package app is a site where things go wrong, for the tests.
package app

import (
	"errors"
	"strconv"
	"strings"
	"time"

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
	a.Get("/leaving", func(c *Context) (Node, error) {
		send := func(id, to string, items ...Item) Node {
			return Form(append(items, ID(id), Attr("method", "post"), Attr("action", "/leave?to="+to), Input(Attr("name", "text")), Button(Text("Send")), Unsent(Text("Not sent.")))...)
		}
		frame := Target("box")
		return Group(H1(Text("Leaving")), Frame("/box", Named("box")),
			If(c.Query("slow") != "", Group(
				Island(islands.Leaving, islands.LeavingProps{To: "/other"}, Key("page")),
				Island(islands.Leaving, islands.LeavingProps{To: "http://" + strings.Replace(c.Request().Host, "127.0.0.1", "localhost", 1) + "/@plain"}, Key("site")),
				Frame("/slow", Fallback(Text("…"))))),
			send("kept", "kept", frame), send("emptied", "emptied", frame), send("kept-page", "kept"),
			send("sign-in", "sign-in", frame), send("shown", "shown", frame),
			send("elsewhere", "elsewhere", frame), send("elsewhere-page", "elsewhere"),
			A(ID("link"), Href("/members"), frame, Text("Members")),
			A(ID("link-kept"), Href("/nothing"), Text("Nothing"))), nil
	})
	a.Get("/box", func(c *Context) (Node, error) { return P(ID("box"), Text("Box")), nil })
	a.Get("/slow", func(c *Context) (Node, error) {
		select { // the page is still loading until then
		case <-c.Request().Context().Done():
		case <-time.After(10 * time.Second):
		}
		return Node{}, nil
	})
	a.Get("/nothing", func(c *Context) (Node, error) { c.Status = 204; return Node{}, nil })
	a.Post("/leave", func(c *Context) (Node, error) {
		sent++
		switch c.Query("to") {
		case "kept":
			c.Status = 204
		case "emptied":
			c.Status = 205
		case "sign-in":
			c.WholePage()
			c.Redirect("/sign-in?from=form")
		case "shown":
			c.WholePage()
			c.Status = 422
			return H1(Text("Shown")), nil
		case "elsewhere":
			// The same server, but another site to a browser.
			c.Redirect("http://" + strings.Replace(c.Request().Host, "127.0.0.1", "localhost", 1) + "/@plain")
		}
		return Node{}, nil
	})
	a.Get("/sign-in", func(c *Context) (Node, error) { return H1(Text("Sign in")), nil })
	a.Get("/members", func(c *Context) (Node, error) {
		c.WholePage()
		return H1(Text("Members only")), nil
	})
	expired := func(c *Context) (Node, error) { c.WholePage(); c.Redirect("/sign-in"); return Node{}, nil }
	a.Get("/expired", expired)
	a.Get("/late-expired", func(c *Context) (Node, error) { return Frame("/expired", Fallback(Text("…"))), nil })
	a.Get("/lazy-expired", func(c *Context) (Node, error) { return Frame("/expired", Lazy, Fallback(P(Text("…")))), nil })
	a.Get("/late-failed", func(c *Context) (Node, error) {
		return Group(Frame("/fails", Named("bad"), Fallback(Text("…"))), Frame("/nothing", Named("none"), Fallback(P(ID("fallback"), Text("…"))))), nil
	})
	listening := make(chan bool, 1) // the test does, for errors
	a.Get("/listening", func(c *Context) (Node, error) { listening <- true; return Node{}, nil })
	a.Get("/fails", func(c *Context) (Node, error) {
		select {
		case <-listening:
		case <-time.After(3 * time.Second):
		}
		return Node{}, errors.New("no")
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
