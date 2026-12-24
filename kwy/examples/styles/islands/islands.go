// Package islands has a component whose styles are not needed at first.
package islands

import (
	"context"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/dom"
)

var panel = css.New("panel").Class("panel", "color: rgb(22, 23, 24)")

type PanelProps struct{}

func Panel(h *Handle[PanelProps]) Render {
	open := false
	return func() Node {
		return Div(
			Button(On("click", func(ctx context.Context, e dom.Event) {
				open = !open
				h.Update()
			}), Text("Panel")),
			If(open, P(Class(panel), Text("Open"))))
	}
}
