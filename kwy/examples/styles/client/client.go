// Package client is an app that runs entirely in the browser.
package client

import (
	"context"

	"pkg.termer.net/esgo/meta"
	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/dom"
	//js:dynamic
	"pkg.termer.net/kwy/examples/styles/heavy"
)

var heading = css.Class("heading", "color: rgb(1, 2, 3)")

var side = css.New("side").Class("side", "color: rgb(28, 29, 30)")

func New() *App {
	a := &App{Title: "Client"}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(H1(Class(heading), Text("Client")), P(Class(side), Text("Side")), A(Href("/heavy"), Text("Heavy")), Component(More, MoreProps{})), nil
	})
	a.Get("/heavy", func(c *Context) (n Node, err error) {
		err = meta.Dyn(func() { n = heavy.Chart() })
		return n, err
	})
	return a
}

type MoreProps struct{}

// More shows a chart once its code has loaded.
func More(h *Handle[MoreProps]) Render {
	var content Node
	return func() Node {
		return Div(Button(On("click", func(ctx context.Context, e dom.Event) {
			if err := meta.Dyn(func() { content = heavy.Chart() }); err != nil {
				content = Text(err.Error())
			}
			h.Update()
		}), Text("More")), content)
	}
}
