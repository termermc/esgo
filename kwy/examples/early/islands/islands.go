// Package islands has a form that shows the events it gets.
package islands

import (
	"context"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

type SurveyProps struct{}

// Survey keeps the name in its state, so rendering again would replace a name that it
// does not know about.
func Survey(h *Handle[SurveyProps]) Render {
	name, about, events, color, count := "", "", "", "red", 0
	return func() Node {
		text := func(id string, set func(string)) []Item {
			var items []Item
			for _, kind := range []string{"input", "change"} {
				items = append(items, On(kind, func(ctx context.Context, e dom.Event) {
					set(e.Target().Value())
					events += id + " " + kind + " " + e.Target().Value() + ", "
					h.Update()
				}))
			}
			return append(items, ID(id))
		}
		check := func(id string) []Item {
			var items []Item
			for _, kind := range []string{"input", "change"} {
				items = append(items, On(kind, func(ctx context.Context, e dom.Event) {
					if id == "red" || id == "blue" {
						color = id
					}
					events += id + " " + kind + " " + strconv.FormatBool(e.Target().Checked()) + ", "
					h.Update()
				}))
			}
			return append(items, ID(id))
		}
		none := func(string) {}
		return Div(
			Input(append(text("name", func(s string) { name = s }), Attr("value", name))...),
			El("textarea", append(text("about", func(s string) { about = s }), Attr("value", about))...),
			El("select", append(text("size", none), El("option", Attr("value", "s"), Text("S")), El("option", Attr("value", "l"), Text("L")))...),
			Input(append(check("news"), Attr("type", "checkbox"))...),
			Input(append(check("red"), Attr("type", "radio"), Attr("name", "color"), AttrIf("checked", color == "red"))...),
			Input(append(check("blue"), Attr("type", "radio"), Attr("name", "color"), AttrIf("checked", color == "blue"))...),
			Input(ID("range"), Attr("type", "range")),
			Button(ID("more"), On("click", func(ctx context.Context, e dom.Event) {
				count++
				h.Update()
			}), El("b", Text("More: ")), Text(strconv.Itoa(count))),
			Button(ID("go"), On("click", func(ctx context.Context, e dom.Event) { Navigate(" JavaScript:window.ran=1") })),
			If(count > 0, A(ID("link"), Href("java\nscript:window.ran=1"), Text("Unsafe"))),
			Form(Input(Attr("name", "q")), Button(ID("send"), Text("Send"))),
			P(ID("events"), Text(events)))
	}
}
