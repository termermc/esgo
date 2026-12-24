// Package islands has an input that works in another way without JavaScript.
package islands

import (
	"context"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

// NoScript is only for browsers without JavaScript.
func NoScript(name string) Node {
	return El("noscript", El("iframe", Attr("src", "/@frame?"+name)), Input(Attr("name", "file"), Attr("value", "fallback")), P(Text("a < b")))
}

type UploadProps struct{}

func Upload(h *Handle[UploadProps]) Render {
	count := 0
	h.Mounted(func() {
		count = 1
		h.Update()
	})
	return func() Node {
		return Group(Input(Attr("type", "hidden"), Attr("name", "file"), Attr("value", "script")),
			NoScript("island"+strconv.Itoa(count)),
			If(count > 0, NoScript("new")),
			Button(ID("count"), Attr("type", "button"), On("click", func(ctx context.Context, e dom.Event) {
				count++
				h.Update()
			}), Text(strconv.Itoa(count))),
			If(count > 1, h.Children()))
	}
}
