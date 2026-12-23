//go:build js

// Command browser tests the ui package and the components in a real browser. The
// Go test compiles it, serves the page, and collects the results.
package main

import (
	"context"
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"pkg.termer.net/esgo/examples/components/cart"
	"pkg.termer.net/esgo/examples/components/counter"
	"pkg.termer.net/esgo/examples/components/messages"
	"pkg.termer.net/esgo/examples/components/search"
	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/ui"
	"pkg.termer.net/esgo/meta"
)

var results []string

func check(name string, ok bool, details string) {
	if ok {
		results = append(results, "ok "+name)
	} else {
		results = append(results, "FAIL "+name+": "+details)
	}
}

func equal(name, got, want string) { check(name, got == want, "got "+got+", want "+want) }

func byID(id string) js.Value { return js.Global().Get("document").Call("getElementById", id) }

func html(el js.Value) string { return el.Get("innerHTML").String() }

func find(el js.Value, selector string, i int) js.Value {
	return el.Call("querySelectorAll", selector).Index(i)
}

func click(el js.Value, i int) {
	find(el, "button", i).Call("click")
	settle()
}

// settle waits until the page has rendered.
func settle() { time.Sleep(0) }

func waitFor(name string, f func() bool, el js.Value) {
	for i := 0; i < 200; i++ {
		if f() {
			check(name, true, "")
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	check(name, false, "timed out with "+html(el))
}

func container() js.Value {
	el := js.Global().Get("document").Call("createElement", "div")
	js.Global().Get("document").Get("body").Call("append", el)
	return el
}

// props decodes the props that the server used to render a component.
func props(name string) js.Value {
	return js.Global().Get("JSON").Call("parse", byID("props").Get("textContent")).Get(name)
}

func testCounter() {
	el := byID("Counter")
	before := html(el)
	button := find(el, "button", 1)
	ui.Hydrate(dom.ByID("Counter"), counter.Counter, meta.As[counter.Props](props("Counter")))
	equal("hydrating changes nothing", html(el), before)
	click(el, 1)
	click(el, 1)
	click(el, 0)
	equal("counter counts", find(el, "span", 1).Get("textContent").String(), "6")
	check("hydrating keeps elements", find(el, "button", 1).Equal(button), "")
}

func testSearch() {
	el := byID("Search")
	before := html(el)
	ui.Hydrate(dom.ByID("Search"), search.Search, meta.As[search.Props](props("Search")))
	equal("hydrating search changes nothing", html(el), before)
	input := find(el, "input", 0)
	input.Set("value", "  dakota ")
	click(el, 0)
	check("search finds", strings.Contains(html(el), "<li>North Dakota</li><li>South Dakota</li></ul>"), html(el))
	equal("search trims the input", input.Get("value").String(), "dakota")
	check("search selects the input", input.Get("selectionEnd").Int() == 6 && input.Get("selectionStart").Int() == 0, "")
}

func testMessages() {
	el := byID("Messages")
	root := ui.Hydrate(dom.ByID("Messages"), messages.Messages, meta.As[messages.Props](props("Messages")))
	waitFor("messages arrive, and bad ones are ignored", func() bool {
		return html(el) == "<div><p>Connected</p><ul><li>#1 hi</li><li>#2 &lt;b&gt;</li></ul></div>"
	}, el)
	root.Remove()
	equal("removing leaves nothing", html(el), "")
}

func testCart() {
	el := byID("Cart")
	ui.Hydrate(dom.ByID("Cart"), cart.Cart, meta.As[cart.Props](props("Cart")))
	click(el, 0)
	check("cart offers undo", strings.Contains(html(el), "<li>Blue removed<button>Undo</button></li>") && strings.Contains(html(el), "Total: $9.05"), html(el))
	click(el, 0)
	waitFor("undo restores the item", func() bool {
		return strings.Contains(html(el), "Blue $12.50") && strings.Contains(html(el), "Total: $34.05")
	}, el)
	click(el, 0)
	waitFor("undo expires", func() bool { return !strings.Contains(html(el), "Blue") }, el)
	check("other items stay", strings.Contains(html(el), "Kind $9.05"), html(el))
	click(el, 0)
	waitFor("failure is shown", func() bool {
		return strings.Contains(html(el), `<p role="alert">`) && strings.Contains(html(el), "Kind $9.05")
	}, el)
}

var logged []string

func log(s string) { logged = append(logged, s) }

func takeLog() string {
	s := strings.Join(logged, " ")
	logged = nil
	return s
}

type rowProps struct {
	Name string
	Note string
}

// row counts its own clicks, to show that it keeps its state.
func row(h *ui.Handle[rowProps]) ui.Render {
	name := h.Props().Name
	clicks := 0
	log("setup:" + name)
	var el dom.Element
	h.Mounted(func() { log("mounted:" + name + ":" + strconv.FormatBool(js.Value(el).Get("isConnected").Bool())) })
	h.Cleanup(func() { log("cleanup:" + name) })
	return func() ui.Node {
		return ui.Button(
			ui.Ref(func(e dom.Element) { el = e }),
			ui.On("click", func(ctx context.Context, e dom.Event) {
				clicks++
				h.Update()
			}),
			ui.Text(name+strconv.Itoa(clicks)+h.Props().Note),
		)
	}
}

func testKeys() {
	el := container()
	order := []string{"a", "b", "c"}
	note := ""
	var update func() meta.Promise[struct{}]
	list := func(h *ui.Handle[struct{}]) ui.Render {
		update = h.Update
		return func() ui.Node {
			return ui.Div(ui.Map(order, func(name string) ui.Node {
				return ui.Component(row, rowProps{Name: name, Note: note}).Keyed(name)
			}), ui.Text("end"))
		}
	}
	root := ui.Mount(dom.Element(el), list, struct{}{})
	equal("mounted runs on the page", takeLog(), "setup:a setup:b setup:c mounted:a:true mounted:b:true mounted:c:true")
	text := func() string { return el.Get("textContent").String() }
	click(el, 0)
	click(el, 2)
	click(el, 2)
	equal("rows keep their own state", text(), "a1b0c2end")
	a := find(el, "button", 0)
	order = []string{"c", "d", "a"}
	note = "!"
	meta.MustAwait(update())
	equal("state follows keys", text(), "c2!d0!a1!end")
	check("elements follow keys", find(el, "button", 2).Equal(a), "")
	equal("only changed rows start or stop", takeLog(), "cleanup:b setup:d mounted:d:true")
	order = nil
	meta.MustAwait(update())
	equal("all rows can go", html(el), "<div>end</div>")
	order = []string{"x"}
	meta.MustAwait(update())
	equal("rows come back in place", text(), "x0!end")
	takeLog()
	root.Remove()
	equal("removing runs cleanup", takeLog(), "cleanup:x")
}

func testUpdates() {
	el := container()
	renders := 0
	visible := false
	attrs := []ui.Item{ui.Attr("class", "a"), ui.Attr("title", "t")}
	var first, second *ui.Handle[struct{}]
	inner := func(h *ui.Handle[struct{}]) ui.Render {
		second = h
		return func() ui.Node { return ui.If(visible, ui.Span(ui.Text("inner"))) }
	}
	ui.Mount(dom.Element(el), func(h *ui.Handle[struct{}]) ui.Render {
		first = h
		return func() ui.Node {
			renders++
			return ui.Div(append(attrs, ui.Text("<"), ui.Component(inner, struct{}{}), ui.If(visible, ui.P()), ui.Text(">"))...)
		}
	}, struct{}{})
	equal("nothing takes no space", html(el), `<div class="a" title="t">&lt;&gt;</div>`)
	first.Update()
	first.Update()
	meta.MustAwait(first.Update())
	equal("updates are batched", strconv.Itoa(renders), "2")
	visible = true
	meta.MustAwait(second.Update())
	equal("a component appears in its place", html(el), `<div class="a" title="t">&lt;<span>inner</span>&gt;</div>`)
	equal("only that component renders", strconv.Itoa(renders), "2")
	attrs = []ui.Item{ui.Attr("class", "b"), ui.Attr("id", "i")}
	meta.MustAwait(first.Update())
	equal("attributes change", html(el), `<div class="b" id="i">&lt;<span>inner</span><p></p>&gt;</div>`)
}

func testHandlers() {
	el := container()
	var contexts []context.Context
	label := "one"
	root := ui.Mount(dom.Element(el), func(h *ui.Handle[struct{}]) ui.Render {
		return func() ui.Node {
			now := label
			return ui.Button(ui.On("click", func(ctx context.Context, e dom.Event) {
				contexts = append(contexts, ctx)
				log(now)
				label = "two"
				h.Update()
			}))
		}
	}, struct{}{})
	click(el, 0)
	check("a handler starts with its context", contexts[0].Err() == nil, "")
	click(el, 0)
	equal("the latest handler runs once", takeLog(), "one two")
	check("running again cancels the context", contexts[0].Err() == context.Canceled && contexts[1].Err() == nil, "")
	root.Remove()
	check("removing cancels the context", contexts[1].Err() != nil, "")
}

func leafA(h *ui.Handle[string]) ui.Render {
	return func() ui.Node { return ui.Text(h.Props()) }
}

func leafB(h *ui.Handle[string]) ui.Render {
	return func() ui.Node { return ui.Map([]string{"(", h.Props(), ")"}, ui.Text) }
}

// random returns a number from 0 to n-1, always in the same order.
type random struct{ seed int }

func (r *random) next(n int) int {
	r.seed = (r.seed*1103 + 12345) % 1000003
	return r.seed % n
}

func (r *random) nodes(depth int) ui.Node {
	var kids []ui.Node
	used := map[int]bool{}
	for range r.next(6) {
		n := r.node(depth)
		if key := r.next(8); key > 2 && !used[key] {
			used[key] = true
			n = n.Keyed(key)
		}
		kids = append(kids, n)
	}
	return ui.Map(kids, func(n ui.Node) ui.Node { return n })
}

func (r *random) node(depth int) ui.Node {
	text := strconv.Itoa(r.next(100))
	kind := r.next(7)
	if depth == 0 {
		kind = r.next(4)
	}
	switch kind {
	case 0:
		return ui.Text(text)
	case 1:
		return ui.Component(leafA, text)
	case 2:
		return ui.Component(leafB, text)
	case 3:
		return ui.If(false, ui.Text(text))
	case 4:
		return r.nodes(depth - 1)
	case 5:
		return ui.El("section", ui.Attr("class", text), r.nodes(depth-1))
	}
	return ui.Div(r.nodes(depth-1), ui.Text("."))
}

// testRandom checks that changing a page into another gives the same result as
// starting with the other, and as hydrating its HTML.
func testRandom() {
	r := &random{seed: 1}
	el, fresh, server := container(), container(), container()
	content := r.nodes(3)
	page := func(h *ui.Handle[*ui.Handle[string]]) ui.Render { return func() ui.Node { return content } }
	var update func() meta.Promise[struct{}]
	ui.Mount(dom.Element(el), func(h *ui.Handle[string]) ui.Render {
		update = h.Update
		return func() ui.Node { return content }
	}, "")
	size := 0
	for i := range 500 {
		content = r.nodes(3)
		meta.MustAwait(update())
		root := ui.Mount(dom.Element(fresh), page, nil)
		if html(el) != html(fresh) {
			check("random change "+strconv.Itoa(i), false, "got "+html(el)+", want "+html(fresh))
			return
		}
		size += len(html(el))
		root.Remove()

		server.Set("innerHTML", html(el))
		first := server.Get("firstElementChild")
		root = ui.Hydrate(dom.Element(server), page, nil)
		if html(server) != html(el) || !server.Get("firstElementChild").Equal(first) {
			check("random hydration "+strconv.Itoa(i), false, "got "+html(server)+", want "+html(el))
			return
		}
		root.Remove()
	}
	check("random changes", size > 20000, "the pages were too small: "+strconv.Itoa(size))
}

func main() {
	testCounter()
	testSearch()
	testMessages()
	testCart()
	testKeys()
	testUpdates()
	testHandlers()
	testRandom()
	js.Global().Call("report", strings.Join(results, "\n"))
}
