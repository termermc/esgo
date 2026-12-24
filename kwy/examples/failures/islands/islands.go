// Package islands has components that fail.
package islands

import (
	"context"
	"errors"
	"strconv"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

type FragileProps struct{}

// Fragile fails when it renders for the third time, but not later.
func Fragile(h *Handle[FragileProps]) Render {
	count, renders, loops := 0, 0, 0
	loop := false
	button := func(id string, f Handler) Node { return Button(ID(id), On("click", f), Text(id)) }
	h.Mounted(func() { panic("mounted") })
	return func() Node {
		if loop {
			loops++
			h.Update()
		}
		if count == 2 {
			panic(errors.New("cannot count to two"))
		}
		renders++
		return Section(
			P(ID("count"), Text(strconv.Itoa(count))),
			Component(neverStarts, struct{}{}),
			Component(child, childProps{count}),
			button("add", func(ctx context.Context, e dom.Event) {
				count++
				h.Update()
			}),
			button("panic", func(ctx context.Context, e dom.Event) { panic("in a handler") }),
			button("loop", func(ctx context.Context, e dom.Event) {
				loop = true
				h.Update()
			}),
			button("calm", func(ctx context.Context, e dom.Event) {
				loop = false
				h.Update()
			}),
			P(ID("loops"), Text(strconv.FormatBool(loops > 0))),
			P(ID("last"), Text("after the others")))
	}
}

func neverStarts(h *Handle[struct{}]) Render {
	h.Cleanup(func() { panic("cleanup") })
	panic("setup")
}

type childProps struct{ Count int }

func child(h *Handle[childProps]) Render {
	return func() Node {
		if h.Props().Count == 1 {
			panic("the child does not like one")
		}
		return P(ID("child"), Text("child "+strconv.Itoa(h.Props().Count)))
	}
}

type LeavingProps struct {
	To string `json:"to"`
}

// Leaving goes to another page without a link.
func Leaving(h *Handle[LeavingProps]) Render {
	return func() Node {
		return Button(Class("leave"), Attr("data-to", h.Props().To), On("click", func(ctx context.Context, e dom.Event) { Navigate(h.Props().To) }), Text(h.Props().To))
	}
}
