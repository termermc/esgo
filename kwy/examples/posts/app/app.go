// Package app has a post with comments, which redirects to them, and inputs that have
// another version for browsers without JavaScript.
package app

import (
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/examples/posts/islands"
)

var comment = css.Class("comment", `
	height: 100vh;
	&:target { color: rgb(1, 2, 3) }
`)

func New() *App {
	comments, loads := 2, 0
	a := &App{Title: "Posts", Layout: func(c *Context, page Node) Node { return Main(page) }}
	form := func(id, action string, items ...Item) Node {
		return Form(append(items, ID(id), Attr("method", "post"), Attr("action", action),
			Input(Attr("name", "text")), Button(Text("Send")), Unsent(Text("Not sent.")))...)
	}
	list := func() Node {
		var all []int
		for i := range comments {
			all = append(all, i+1)
		}
		return Group(Map(all, func(i int) Node {
			return P(Class(comment), ID("c-"+strconv.Itoa(i)), Text("Comment "+strconv.Itoa(i)))
		}), form("reply", "/comments", Target("")))
	}
	add := func(to string, whole bool) Action {
		return func(c *Context) (Node, error) {
			comments++
			if whole {
				c.WholePage()
			}
			c.Redirect(to + "#c-" + strconv.Itoa(comments))
			return Node{}, nil
		}
	}
	redirect := func(to string) Action {
		return func(c *Context) (Node, error) { c.Redirect(to); return Node{}, nil }
	}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(H1(Text("Home")), A(ID("permalink"), Href("/c/2"), Text("Comment")), A(ID("twice"), Href("/twice"), Text("Twice")),
			A(ID("loop"), Href("/loop"), Text("Loop")), A(ID("upload"), Href("/upload"), Text("Upload")), A(ID("to-post"), Href("/post"), Text("Post")), form("other", "/new")), nil
	})
	a.Get("/post", func(c *Context) (Node, error) {
		loads++
		c.Title = "Post"
		c.Head = []Node{El("meta", Attr("name", "description"), Attr("content", "A post")), El("link", Attr("rel", "canonical"), Attr("href", "/post")),
			El("noscript", El("meta", Attr("http-equiv", "refresh"), Attr("content", "60")))}
		return Group(H1(Text("Post")), P(ID("loads"), Text(strconv.Itoa(loads))), form("new", "/post"), form("whole", "/whole", Target("comments")),
			Frame("/comments", Named("comments"))), nil
	})
	a.Post("/post", add("/post", false))
	a.Post("/new", add("/post", false))
	a.Post("/whole", add("/post", true))
	a.Get("/comments", func(c *Context) (Node, error) { return list(), nil })
	a.Post("/comments", add("/comments", false))
	a.Get("/c/{id}", func(c *Context) (Node, error) { c.Redirect("/post#c-" + c.Param("id")); return Node{}, nil })
	a.Get("/twice", redirect("/again#c-1"))
	a.Get("/again", redirect("/post")) // keeps the fragment
	a.Get("/loop", redirect("/loop#x"))

	fallback := func(id string) Node {
		return Form(ID(id), Input(Attr("type", "hidden"), Attr("name", "file"), Attr("value", "script")), islands.NoScript(id))
	}
	a.Get("/upload", func(c *Context) (Node, error) {
		c.Head = []Node{El("meta", Attr("name", "description"), Attr("content", "An upload"))}
		return Group(H1(Text("Upload")), fallback("page"), Frame("/upload/frame", InBrowser),
			Form(ID("island"), Island(islands.Upload, islands.UploadProps{}, Div(ID("children"), islands.NoScript("children"))))), nil
	})
	a.Get("/tools", func(c *Context) (Node, error) { return Island(islands.Tools, islands.ToolsProps{}), nil })
	a.Get("/upload/frame", func(c *Context) (Node, error) { return fallback("frame"), nil })
	return a
}
