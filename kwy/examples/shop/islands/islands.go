// Package islands has the parts of the shop that run in the browser.
package islands

import (
	"context"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/dom"
)

var counter = css.Class("counter", `
	border: 1px solid var(--accent);
	border-radius: 4px;
	&:hover { background: #eee }
`)

type CounterProps struct {
	Label   string `json:"label"`
	Initial int    `json:"initial"`
}

// Counter counts clicks. Its state survives navigation if the next page has it
// too.
func Counter(h *Handle[CounterProps]) Render {
	count := h.Props().Initial
	return func() Node {
		return Button(Class(counter),
			On("click", func(ctx context.Context, e dom.Event) {
				count++
				h.Update()
			}),
			Text(h.Props().Label+": "+strconv.Itoa(count)))
	}
}

var disclosure = css.Class("disclosure", `
	[aria-expanded="true"] { font-weight: bold }
`)

type DisclosureProps struct {
	Title string `json:"title"`
}

// Disclosure shows and hides its children. They stay HTML from the server, so the
// browser never downloads the code that rendered them.
func Disclosure(h *Handle[DisclosureProps]) Render {
	open := false
	return func() Node {
		return Section(Class(disclosure),
			Button(
				Attr("aria-expanded", strconv.FormatBool(open)),
				On("click", func(ctx context.Context, e dom.Event) {
					open = !open
					h.Update()
				}),
				Text(h.Props().Title)),
			If(open, h.Children()))
	}
}

type ReloadProps struct {
	Frame string `json:"frame"`
}

// Reload loads a frame again.
func Reload(h *Handle[ReloadProps]) Render {
	busy := false
	return func() Node {
		return Button(AttrIf("disabled", busy),
			On("click", func(ctx context.Context, e dom.Event) {
				busy = true
				h.Update()
				if f := FrameNamed(h.Props().Frame); f != nil {
					f.Reload()
				}
				busy = false
				h.Update()
			}),
			Text("Refresh"))
	}
}
