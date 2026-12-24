// Package app has pages that need different style sheets, for the tests.
package app

import (
	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/examples/styles/islands"
)

var _ = css.Raw(`body { margin: 0; background: rgb(1, 1, 1); color: rgb(200, 200, 200) }`)

var title = css.Class("title", "color: rgb(1, 2, 3)")

var (
	editor = css.New("editor")

	editorPage = editor.Class("editor-page", `
		h1 { color: rgb(4, 5, 6) }
		body:has(&) { background: rgb(7, 8, 9) }
	`)
	// It comes after the global sheet, so it can change what that sets.
	editorTitle = editor.Class("editor-title", "color: rgb(10, 11, 12)")
)

var late = css.New("late").Class("late", "color: rgb(13, 14, 15)")

var box = css.New("box").Class("box", "color: rgb(16, 17, 18)")

var mirror = css.Vendor("mirror", ".cm-line { color: rgb(19, 20, 21) }").Class("mirror", "padding: 3px")

// New returns the app. wait delays the late frame.
func New(wait func()) *App {
	a := &App{Title: "Styles", Layout: func(c *Context, page Node) Node {
		return Group(Nav(A(Href("/"), Text("Home")), A(Href("/editor"), Text("Editor")), A(Href("/late"), Text("Late")), A(Href("/vendor"), Text("Vendor"))), Main(page))
	}}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(
			H1(Class(title), Text("Home")),
			A(ID("open"), Href("/box"), Target("box"), Text("Box")),
			Frame("/empty", Named("box")),
			Island(islands.Panel, islands.PanelProps{})), nil
	})
	a.Get("/editor", func(c *Context) (Node, error) {
		return Div(Class(editorPage), H1(Text("Editor")), P(Class(title, "", editorTitle), Text("Text"))), nil
	})
	a.Get("/late", func(c *Context) (Node, error) {
		return Group(H1(Text("Late")), Frame("/late/content", Fallback(P(Text("Loading…"))))), nil
	})
	a.Get("/late/content", func(c *Context) (Node, error) {
		wait()
		return Group(P(Class(late), Text("Content")), Frame("/box", Fallback(P(Text("More…"))))), nil
	})
	a.Get("/vendor", func(c *Context) (Node, error) {
		return Div(Class(mirror), H1(Text("Vendor")), P(Class("cm-line"), Text("Line"))), nil
	})
	a.Get("/box", func(c *Context) (Node, error) { return P(Class(box), Text("In a box")), nil })
	a.Get("/empty", func(c *Context) (Node, error) { return Node{}, nil })
	return a
}
