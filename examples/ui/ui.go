// Package ui is a small component library, and a sketch of the future framework.
// Components are functions that run once and return a function that renders.
//
// The same components render to HTML in native Go, and to the page in a browser.
package ui

import (
	"context"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/meta"
)

// Render returns a component's current content.
type Render func() Node

// Handler handles an event. ctx is canceled when the same handler runs again or
// its element is removed.
//
//js:async
type Handler func(ctx context.Context, e dom.Event)

// Handle connects a component to the page.
type Handle[P any] struct {
	props *P
	in    *instance
}

//js:inline
func (h *Handle[P]) Props() P { return *h.props }

// Update renders again soon. The promise resolves once the page has changed.
func (h *Handle[P]) Update() meta.Promise[struct{}] { return h.in.update() }

// Mounted runs f in the browser once the component is on the page.
func (h *Handle[P]) Mounted(f func()) { h.in.onMounted(f) }

// Cleanup runs f when the component is removed.
func (h *Handle[P]) Cleanup(f func()) { h.in.onCleanup(f) }

// Item is anything that can go inside an element.
type Item interface{ add(n *Node) }

// Node is content to render: an element, text, a component, or a group of nodes
// without an element of its own. Nodes never change after they are created.
//
//js:ref
type Node struct {
	tag       string // empty for a group or component, and "#text" for text
	text      string
	key       any
	attrs     []attr
	events    []event
	ref       func(el dom.Element)
	kids      []Node
	component *component
}

func (n Node) add(to *Node) { meta.Push(&to.kids, n) }

// Keyed returns n with a key, like Key does for elements.
func (n Node) Keyed(key any) Node {
	n.key = key
	return n
}

//js:ref
type attr struct{ name, value string }

func (a attr) add(to *Node) { meta.Push(&to.attrs, a) }

//js:ref
type event struct {
	name string
	f    Handler
}

func (e event) add(to *Node) { meta.Push(&to.events, e) }

type keyItem struct{ key any }

func (k keyItem) add(to *Node) { to.key = k.key }

type refItem struct{ f func(el dom.Element) }

func (r refItem) add(to *Node) { to.ref = r.f }

// component is a use of a component. Its functions know the type of its props.
type component struct {
	setup any // identifies the component
	start func(in *instance)
	// update gives new props to an instance of the same component.
	update func(in *instance)
}

// Component returns a node for a component. It is set up once, and gets new props
// when the component that it is in renders again.
//
//js:readonly
func Component[P any](setup func(*Handle[P]) Render, props P) Node {
	return Node{component: &component{
		setup: setup,
		start: func(in *instance) {
			h := &Handle[P]{&props, in}
			keep(in, h)
			in.render = current(setup)(h)
		},
		update: func(in *instance) { setProps(in, &props) },
	}}
}

//js:readonly
func El(tag string, items ...Item) Node {
	n := Node{tag: tag}
	for _, item := range items {
		item.add(&n)
	}
	return n
}

//js:readonly
func Div(items ...Item) Node { return El("div", items...) }

//js:readonly
func Span(items ...Item) Node { return El("span", items...) }

//js:readonly
func P(items ...Item) Node { return El("p", items...) }

//js:readonly
func Ul(items ...Item) Node { return El("ul", items...) }

//js:readonly
func Li(items ...Item) Node { return El("li", items...) }

//js:readonly
func Form(items ...Item) Node { return El("form", items...) }

//js:readonly
func Input(items ...Item) Node { return El("input", items...) }

//js:readonly
func Button(items ...Item) Node { return El("button", items...) }

//js:readonly
func Text(s string) Node { return Node{tag: "#text", text: s} }

//js:readonly
func Attr(name, val string) Item { return attr{name, val} }

// Key identifies an element among its siblings, so that it keeps its state when
// their order changes.
//
//js:readonly
func Key(key any) Item { return keyItem{key} }

//js:readonly
func On(name string, f Handler) Item { return event{name, f} }

// Ref calls f with the element once it exists, before Mounted functions run.
//
//js:readonly
func Ref(f func(el dom.Element)) Item { return refItem{f} }

// If returns n if cond is true, and otherwise nothing.
//
//js:readonly
func If(cond bool, n Node) Node {
	if cond {
		return n
	}
	return Node{}
}

// Map renders each value in s.
//
//js:readonly
func Map[T any](s []T, f func(T) Node) Node {
	var kids []Node
	for _, v := range s {
		kids = append(kids, f(v))
	}
	return Node{kids: kids}
}
