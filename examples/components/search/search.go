// Package search is adapted from Remix's demos/frames state-search-page.
package search

import (
	"context"
	"strings"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/meta"
	"pkg.termer.net/esgo/examples/ui"
)

type Props struct {
	InitialQuery string
	States       []string
}

func matching(states []string, query string) []string {
	var out []string
	for _, s := range states {
		if strings.Contains(strings.ToLower(s), strings.ToLower(query)) {
			out = append(out, s)
		}
	}
	return out
}

func Search(h *ui.Handle[Props]) ui.Render {
	query := h.Props().InitialQuery
	var input dom.Element

	return func() ui.Node {
		return ui.Div(
			ui.Form(
				ui.On("submit", func(ctx context.Context, e dom.Event) {
					e.PreventDefault()
					query = strings.TrimSpace(input.Value())
					meta.Await(h.Update())
					input.Select()
				}),
				ui.Input(
					ui.Attr("value", query),
					ui.Ref(func(el dom.Element) { input = el }),
				),
				ui.Button(ui.Text("Search")),
			),
			ui.If(query == "", ui.P(ui.Text("Enter a state name."))),
			ui.If(query != "", ui.Ul(
				ui.Map(matching(h.Props().States, query), func(s string) ui.Node {
					return ui.Li(ui.Text(s))
				}),
			)),
		)
	}
}
