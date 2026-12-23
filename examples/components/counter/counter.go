// Package counter is adapted from Remix's demos/frames counter.
package counter

import (
	"context"
	"strconv"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/ui"
)

type Props struct {
	InitialCount int
	Label        string
}

func Counter(h *ui.Handle[Props]) ui.Render {
	count := h.Props().InitialCount

	step := func(n int) ui.Item {
		return ui.On("click", func(ctx context.Context, e dom.Event) {
			count += n
			h.Update()
		})
	}

	isOpen := false

	return func() ui.Node {
		return ui.Div(
			ui.Span(ui.Text(h.Props().Label)),
			ui.Button(step(-1), ui.Text("−")),
			ui.Span(ui.Text(strconv.Itoa(count))),
			ui.Button(step(1), ui.Text("+")),
			ui.Button(
				ui.Text("Open"),
				ui.On("click", func(ctx context.Context, e dom.Event) {
					e.PreventDefault()
					isOpen = true
					h.Update()
				}),
			),
			ui.If(isOpen,
				ui.Text("hello!!"),
			),
		)
	}
}
