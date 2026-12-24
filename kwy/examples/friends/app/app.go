// Package app is an app that runs entirely in the browser: a sidebar that stays,
// and pages with parameters. It is a sketch of what FriendNet's web UI needs.
package app

import (
	"context"
	"errors"
	"strings"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

func New(s *State) *App {
	a := &App{Title: "Friends", Lang: "en"}
	a.Layout = func(c *Context, page Node) Node {
		return Div(Class("container"),
			Header(A(Href("/"), Text("Friends")), A(Href("/search"), Text("Search")), A(Href("/create"), Text("Add"))),
			Component(Sidebar, SidebarProps{State: s, Path: c.Path}),
			Main(page))
	}
	a.Failed = func(c *Context, err error) Node { return P(Attr("role", "alert"), Text(err.Error())) }
	a.Get("/", func(c *Context) (Node, error) { return H1(Text("Welcome")), nil })
	a.Get("/create", func(c *Context) (Node, error) {
		return Form(Attr("method", "post"), Attr("action", "/create"),
			Input(Attr("name", "name"), Attr("aria-label", "Name")), Button(Text("Create"))), nil
	})
	a.Post("/create", func(c *Context) (Node, error) {
		name := strings.TrimSpace(c.Form("name"))
		if name == "" {
			return Node{}, errors.New("a server needs a name")
		}
		c.Redirect("/server/" + s.Add(name).ID)
		return Node{}, nil
	})
	a.Get("/server/{id}", func(c *Context) (Node, error) {
		srv := s.Find(c.Param("id"))
		if srv == nil {
			c.Status = 404
			return H1(Text("No such server")), nil
		}
		c.Title = srv.Name
		// The key makes each server start with new state.
		return Component(ServerPage, ServerPageProps{State: s, Server: srv}, Key(srv.ID)), nil
	})
	a.Get("/server/{id}/users", func(c *Context) (Node, error) {
		srv := s.Find(c.Param("id"))
		if srv == nil {
			return Node{}, errors.New("no such server")
		}
		return Ul(ID("users"), Map(srv.Users, func(name string) Node {
			return Li(A(Href("/browse/"+srv.ID+"/"+name+"/music/a%20b.mp3"), Text(name)))
		})), nil
	})
	a.Get("/browse/{id}/{user}/{path...}", func(c *Context) (Node, error) {
		return P(ID("path"), Text(c.Param("user")+": "+c.Param("path"))), nil
	})
	a.Get("/profile", func(c *Context) (Node, error) {
		return Group(H1(Text("Profile")), Frame("/profile/details", Fallback(Text("Loading…")))), nil
	})
	a.Get("/profile/details", func(c *Context) (Node, error) {
		c.WholePage() // nobody has signed in
		c.Redirect("/sign-in")
		return Node{}, nil
	})
	a.Get("/sign-in", func(c *Context) (Node, error) { return H1(Text("Sign in")), nil })
	a.Get("/framed-terms", func(c *Context) (Node, error) { return Frame("/terms"), nil })
	a.Get("/terms", func(c *Context) (Node, error) { c.WholePage(); return H1(Text("Terms")), nil })
	a.Get("/nothing", func(c *Context) (Node, error) { c.Status = 204; return Node{}, nil })
	a.Get("/help", func(c *Context) (Node, error) { c.Redirect("http://help.invalid/"); return Node{}, nil })
	a.Get("/search", func(c *Context) (Node, error) {
		return Component(SearchPage, SearchProps{State: s, Query: c.Query("q")}), nil
	})
	return a
}

type SidebarProps struct {
	State *State
	Path  string
}

func Sidebar(h *Handle[SidebarProps]) Render {
	h.Props().State.Watch(h)
	return func() Node {
		p := h.Props()
		return Aside(Details(AttrIf("open", true),
			Summary(Text("Servers")),
			Ul(Map(p.State.servers, func(srv *Server) Node {
				url := "/server/" + srv.ID
				status := "○ "
				if srv.Online {
					status = "● "
				}
				return Li(Key(srv.ID), A(Href(url), AttrIf("aria-current", p.Path == url), Text(status+srv.Name)))
			}))))
	}
}

type ServerPageProps struct {
	State  *State
	Server *Server
}

func ServerPage(h *Handle[ServerPageProps]) Render {
	h.Props().State.Watch(h)
	return func() Node {
		p := h.Props()
		label := "Connect"
		if p.Server.Online {
			label = "Disconnect"
		}
		return Group(
			H1(Text(p.Server.Name)),
			Button(Class("connect"), On("click", func(ctx context.Context, e dom.Event) { p.State.Toggle(p.Server.ID) }), Text(label)),
			Frame("/server/"+p.Server.ID+"/users", Fallback(P(Text("Loading users…")))))
	}
}

type SearchProps struct {
	State *State
	Query string
}

func SearchPage(h *Handle[SearchProps]) Render {
	var input dom.Element
	h.Mounted(func() { input.Focus() })
	return func() Node {
		p := h.Props()
		return Group(
			Form(Attr("action", "/search"),
				Input(Attr("name", "q"), Attr("aria-label", "Search"), Attr("value", p.Query), Ref(func(el dom.Element) { input = el })),
				Button(Text("Search"))),
			If(p.Query != "", Ul(ID("results"), Map(p.State.Search(p.Query), func(r Result) Node {
				return Li(Key(r.Server.ID+"/"+r.User), Text(r.User+" @ "+r.Server.Name))
			}))))
	}
}
