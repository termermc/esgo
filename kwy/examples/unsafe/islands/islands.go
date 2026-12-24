// Package islands has a component with HTML that changes in the browser.
package islands

import (
	"context"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

type PreviewProps struct{}

func Preview(h *Handle[PreviewProps]) Render {
	version, hidden, bad, started := 0, false, false, false
	h.Mounted(func() {
		started = true
		h.Update()
	})
	button := func(name string, f func()) Node {
		return Button(On("click", func(ctx context.Context, e dom.Event) {
			f()
			h.Update()
		}), Text(name))
	}
	return func() Node {
		v := strconv.Itoa(version)
		show := func(html string) Node { return If(!hidden, UnsafeHTML(html)) }
		text := "<b>Version " + v + "</b><details><summary>Text</summary></details>"
		if bad {
			text = "<b>Bad</b><!--]-->"
		}
		return Div(AttrIf("data-started", started),
			Div(ID("preview"), Text("Before "), show(text), Text("After")),
			Table(Tbody(ID("rows"), Tr(Td(Text("first"))), show("<tr><td>"+v+"</td></tr>"), Tr(Td(Text("last"))))),
			El("svg", show(`<circle r="`+v+`"/>`)),
			button("Next", func() { version++ }),
			button("Hide", func() { hidden = !hidden }),
			button("Bad", func() { bad = true }))
	}
}

type LateProps struct{}

// Late handles clicks on a button that is not its own.
func Late(h *Handle[LateProps]) Render {
	count := 0
	return func() Node {
		return Div(ID("late"), On("click", func(ctx context.Context, e dom.Event) {
			count++
			h.Update()
		}), UnsafeHTML(`<button type="button">Late</button>`), Text(strconv.Itoa(count)))
	}
}
