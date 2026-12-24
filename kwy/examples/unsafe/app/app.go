// Package app has a page with HTML that Kwy did not make.
package app

import (
	"html"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/unsafe/islands"
)

func New() *App {
	a := &App{Title: "Unsafe"}
	a.Get("/", func(c *Context) (Node, error) {
		id := c.Query("id")
		if id == "" {
			id = "1"
		}
		return Group(
			Article(ID("post"), UnsafeHTML("<b>Post "+html.EscapeString(id)+"</b> &amp; <i>more</i>")),
			A(ID("next"), Href("/?id=2"), Text("Next post")),
			Island(islands.Preview, islands.PreviewProps{}),
			Div(Attr("style", "height: 300vh")),
			Island(islands.Late, islands.LateProps{}, WhenVisible)), nil
	})
	return a
}
