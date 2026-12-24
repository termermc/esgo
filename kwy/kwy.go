// Package kwy is a web framework for Go. The same components and routes can run
// on a server, be exported as static files, or run entirely in a browser.
//
// Pages are HTML. Only the components marked with Island run in the browser, and
// each one loads only its own code. Frames are parts of a page with their own
// URL. They get their content from a server, a static file, or a route that runs
// in the page.
package kwy

import (
	"context"

	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/kwy/dom"
)

// Render returns a component's current content.
type Render func() Node

// Handler handles an event. ctx is canceled when the same handler runs again or
// its element is removed.
//
//js:async
type Handler func(ctx context.Context, e dom.Event)

// Handle connects a component to the page.
//
// A component is a function that takes a *Handle and returns a Render. It runs
// once for each use, so its variables are the component's state. On a server it
// also runs once, so work that is only for the browser belongs in Mounted.
type Handle[P any] struct {
	props *P
	in    *instance
}

// Props returns the latest props from the parent.
//
//js:inline
func (h *Handle[P]) Props() P { return *h.props }

// Children returns the nodes that were given to Component or Island after the
// props. An island must not render them more than once.
func (h *Handle[P]) Children() Node { return h.in.children }

// Update renders again soon. The promise resolves once the page has changed. It
// does nothing on a server.
func (h *Handle[P]) Update() meta.Promise[struct{}] { return h.in.update() }

// Mounted runs f in the browser once the component is on the page.
func (h *Handle[P]) Mounted(f func()) { h.in.onMounted(f) }

// Cleanup runs f in the browser when the component is removed.
func (h *Handle[P]) Cleanup(f func()) { h.in.onCleanup(f) }

// Frame returns the frame that the component is in. It is only for the browser.
func (h *Handle[P]) Frame() *FrameHandle { return h.in.frame() }

// Item is anything that can go inside an element.
type Item interface{ add(n *Node) }

// Node is content to render: an element, text, a component, a frame, or a group
// of nodes without an element of its own. Nodes never change after they are
// created. The zero Node is nothing.
//
//js:ref
type Node struct {
	tag       string // empty for a group or component, or one of the constants
	text      string
	key       string
	attrs     []attr
	events    []event
	ref       func(el dom.Element)
	kids      []Node
	component *component
	frame     *frameSpec
	slot      *slot
}

// These tags are for nodes that are not elements.
const (
	textTag  = "#text"
	frameTag = "#frame"
	slotTag  = "#slot"
	htmlTag  = "#html"
)

func (n Node) add(to *Node) { meta.Push(&to.kids, n) }

//js:ref
type attr struct{ name, value string }

func (a attr) add(to *Node) { meta.Push(&to.attrs, a) }

//js:ref
type event struct {
	name string
	f    Handler
}

func (e event) add(to *Node) { meta.Push(&to.events, e) }

type noItem struct{}

func (noItem) add(to *Node) {}

type keyItem struct{ key string }

func (k keyItem) add(to *Node) { to.key = k.key }

type refItem struct{ f func(el dom.Element) }

func (r refItem) add(to *Node) { to.ref = r.f }

// component is a use of a component. Its functions know the type of its props.
type component struct {
	setup any // identifies the component
	start func(in *instance)
	// update gives new props to an instance of the same component.
	update func(in *instance)
	island *islandSpec // nil if it is not an island
}

// Component returns a node for a component. Items can be a Key, and nodes for
// Handle.Children.
//
//js:readonly
func Component[P any](setup func(*Handle[P]) Render, props P, items ...Item) Node {
	n := newComponent(setup, &props)
	for _, item := range items {
		item.add(&n)
	}
	return n
}

// newComponent keeps props, which must not change later.
//
//js:readonly
func newComponent[P any](setup func(*Handle[P]) Render, props *P) Node {
	return Node{component: &component{
		setup: setup,
		start: func(in *instance) {
			h := &Handle[P]{props, in}
			keep(in, h)
			in.render = newest(setup)(h)
		},
		update: func(in *instance) { setProps(in, props) },
	}}
}

// When is when an island's code loads. It is also an Item for Island.
type When string

const (
	WhenLoaded  When = "now"     // as soon as possible, which is the default
	WhenIdle    When = "idle"    // once the browser has nothing else to do
	WhenVisible When = "visible" // once the island is on the screen, or nearly
)

func (w When) add(to *Node) {
	if to.component != nil && to.component.island != nil {
		to.component.island.when = w
	}
}

// Island is like Component, but also makes the component work on pages that are
// HTML from a server or a static file. The browser loads its code, and uses the
// HTML that is already there. Everything outside islands stays plain HTML.
//
// setup must be a function declared in a package, without type parameters. Props
// must be a struct type that has a name, and that JSON can represent. Nodes among the items are
// not part of the island: they stay HTML, wherever Handle.Children puts them.
//
//js:readonly
func Island[P any](setup func(*Handle[P]) Render, props P, items ...Item) Node {
	n := newComponent(setup, &props)
	n.component.island = newIsland(setup, props)
	for _, item := range items {
		item.add(&n)
	}
	return n
}

// frameSpec is a use of a frame.
type frameSpec struct {
	src, name string
	fallback  *Node
	load      frameLoad
}

type frameLoad string

// Items for Frame, which control how its content loads.
const (
	// Lazy loads the content once the frame is on the screen, or nearly.
	Lazy frameLoad = "lazy"
	// InBrowser always loads the content from the browser. An exported page then
	// has a part that is not static.
	InBrowser frameLoad = "load"
)

func (l frameLoad) add(to *Node) {
	if to.frame != nil {
		to.frame.load = l
	}
}

type frameName string

func (n frameName) add(to *Node) {
	if to.frame != nil {
		to.frame.name = string(n)
	}
}

type fallback struct{ n Node }

func (f fallback) add(to *Node) {
	if to.frame != nil {
		to.frame.fallback = &f.n
	}
}

// Frame shows the content of a route, without the App's Layout. src is a path,
// optionally with a query.
//
// A server includes the content in the page. If the frame has a Fallback, the
// page does not wait for the content: the server sends it later, in the same
// response.
//
//js:readonly
func Frame(src string, items ...Item) Node {
	n := Node{tag: frameTag, frame: &frameSpec{src: src}}
	for _, item := range items {
		item.add(&n)
	}
	return n
}

// Named gives a frame a name, for FrameNamed and Target.
//
//js:readonly
func Named(name string) Item { return frameName(name) }

// Fallback is what a frame shows until its content is there.
//
//js:readonly
func Fallback(n Node) Item { return fallback{n} }

// Target makes a link or form load its result into a frame with a name, instead
// of the whole page. The address bar still changes, except for method="post". An empty
// name is the frame that the link or form is in.
//
//js:readonly
func Target(name string) Item { return attr{"data-frame-target", name} }

// Source makes a link with a Target load another URL than its href.
//
//js:readonly
func Source(src string) Item { return attr{"data-frame-src", src} }

// Unsent returns content of a form that is hidden, unless the form could not be sent.
// This needs JavaScript; without it, the browser tells that itself.
//
//js:readonly
func Unsent(items ...Item) Node {
	n := El("div", Attr("data-unsent", ""), Attr("hidden", ""), Attr("role", "alert"))
	for _, item := range items {
		item.add(&n)
	}
	return n
}

// FullLoad makes the browser follow a link or submit a form without Kwy. Links to files
// need it, because the file is requested twice otherwise.
//
//js:readonly
func FullLoad() Item { return attr{"data-full-load", ""} }

// Key identifies a node among its siblings, so that it keeps its state when their
// order changes.
//
//js:readonly
func Key(key string) Item { return keyItem{key} }

// On handles an event, which only works inside an island or in a page that the
// browser renders.
//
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
		meta.Push(&kids, f(v))
	}
	return Node{kids: kids}
}
