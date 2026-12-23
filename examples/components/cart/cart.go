// Package cart is adapted from Remix's demos/record-store cart-items. Removing
// an item shows an undo button for two seconds.
package cart

import (
	"context"
	"strconv"
	"time"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/ui"
)

const undoDelay = 2 * time.Second

// Item is never modified after it is created, so it does not need copying.
//
//js:ref
type Item struct {
	ID       int
	Title    string
	Cents    int
	Quantity int
}

type Props struct{ Items []Item }

type phase string

const (
	canUndo   phase = "undo"
	restoring phase = "restoring"
)

type removal struct {
	item  Item
	phase phase
	timer *time.Timer
}

func (r *removal) stop() {
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
}

func dollars(cents int) string {
	rest := strconv.Itoa(cents % 100)
	if len(rest) == 1 {
		rest = "0" + rest
	}
	return "$" + strconv.Itoa(cents/100) + "." + rest
}

func Cart(h *ui.Handle[Props]) ui.Render {
	removed := map[int]*removal{}
	failed := false

	var order []int
	for _, item := range h.Props().Items {
		order = append(order, item.ID)
	}

	h.Cleanup(func() {
		for _, r := range removed {
			r.stop()
		}
		clear(removed)
	})

	remove := func(ctx context.Context, item Item) {
		r := &removal{item: item, phase: canUndo}
		r.timer = time.AfterFunc(undoDelay, func() {
			if removed[item.ID] == r && r.phase == canUndo {
				delete(removed, item.ID)
				h.Update()
			}
		})
		removed[item.ID] = r
		failed = false
		h.Update()

		err := h.Submit("DELETE", "/cart/"+strconv.Itoa(item.ID))
		if err != nil && ctx.Err() == nil {
			r.stop()
			delete(removed, item.ID)
			failed = true
			h.Update()
		}
	}

	undo := func(ctx context.Context, r *removal) {
		r.stop()
		r.phase = restoring
		h.Update()
		err := h.Submit("PUT", "/cart/"+strconv.Itoa(r.item.ID))
		delete(removed, r.item.ID)
		failed = err != nil
		h.Update()
	}

	return func() ui.Node {
		items := map[int]Item{}
		for _, item := range h.Props().Items {
			items[item.ID] = item
		}
		for id, r := range removed {
			items[id] = r.item
		}
		var visible []Item
		total := 0
		for _, id := range order {
			item, ok := items[id]
			if !ok {
				continue
			}
			visible = append(visible, item)
			if removed[id] == nil {
				total += item.Cents * item.Quantity
			}
		}
		if len(visible) == 0 {
			return ui.P(ui.Text("Your cart is empty."))
		}

		return ui.Div(
			ui.If(failed, ui.P(ui.Attr("role", "alert"), ui.Text("Could not save. Try again."))),
			ui.Ul(ui.Map(visible, func(item Item) ui.Node {
				if r := removed[item.ID]; r != nil {
					return ui.Li(ui.Key(item.ID),
						ui.Text(item.Title+" removed"),
						ui.If(r.phase == canUndo, ui.Button(
							ui.On("click", func(ctx context.Context, e dom.Event) { undo(ctx, r) }),
							ui.Text("Undo"),
						)),
					)
				}
				return ui.Li(ui.Key(item.ID),
					ui.Text(item.Title+" "+dollars(item.Cents)),
					ui.Button(
						ui.On("click", func(ctx context.Context, e dom.Event) { remove(ctx, item) }),
						ui.Text("Remove"),
					),
				)
			})),
			ui.P(ui.Text("Total: "+dollars(total))),
		)
	}
}
