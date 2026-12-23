// Package ui is a minimal stand-in for the future framework. It can only render
// HTML. ui.js is a hand-written browser version, not expected esgo output.
package ui

import (
	"context"
	"html"
	"strings"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/meta"
)

// Render returns a component's current content.
type Render func() Node

// Handler handles an event. ctx is canceled when the same handler runs again or
// its element is removed.
//
//js:async
type Handler func(ctx context.Context, e dom.Event)

// Handle connects a component to the framework.
type Handle[P any] struct{ props P }

//js:inline
func (h *Handle[P]) Props() P { return h.props }

// Update renders again. The promise resolves once the page has changed.
func (h *Handle[P]) Update() meta.Promise[struct{}] { panic("ui: browser only") }

// Mounted runs f in the browser once the component is on the page.
func (h *Handle[P]) Mounted(f func()) {}

// Cleanup runs f when the component is removed.
func (h *Handle[P]) Cleanup(f func()) {}

// Submit sends a mutation to the server, and updates Props with the response.
//
//js:async
func (h *Handle[P]) Submit(method, url string) error { panic("ui: browser only") }

// Item is anything that can go inside an element.
type Item interface{ add(e *element) }

type element struct{ attrs, content strings.Builder }

// Node is rendered content.
type Node struct{ html string }

func (n Node) add(e *element) { e.content.WriteString(n.html) }

type attr struct{ name, value string }

func (a attr) add(e *element) {
	e.attrs.WriteString(" " + a.name + `="` + html.EscapeString(a.value) + `"`)
}

type ignored struct{}

func (ignored) add(*element) {}

func El(tag string, items ...Item) Node {
	var e element
	for _, item := range items {
		item.add(&e)
	}
	open := "<" + tag + e.attrs.String() + ">"
	if tag == "input" {
		return Node{open}
	}
	return Node{open + e.content.String() + "</" + tag + ">"}
}

func Div(items ...Item) Node     { return El("div", items...) }
func Span(items ...Item) Node    { return El("span", items...) }
func P(items ...Item) Node       { return El("p", items...) }
func Ul(items ...Item) Node      { return El("ul", items...) }
func Li(items ...Item) Node      { return El("li", items...) }
func Form(items ...Item) Node    { return El("form", items...) }
func Input(items ...Item) Node   { return El("input", items...) }
func Button(items ...Item) Node  { return El("button", items...) }
func Text(s string) Node         { return Node{html.EscapeString(s)} }
func Attr(name, val string) Item { return attr{name, val} }
func Key(k int) Item             { return ignored{} }

func On(event string, f Handler) Item { return ignored{} }
func Ref(f func(el dom.Element)) Item { return ignored{} }

// If returns n if cond is true, and otherwise nothing.
func If(cond bool, n Node) Item {
	if cond {
		return n
	}
	return ignored{}
}

// Map renders each value in s.
func Map[T any](s []T, f func(T) Node) Node {
	var b strings.Builder
	for _, v := range s {
		b.WriteString(f(v).html)
	}
	return Node{b.String()}
}

// RenderToString renders a component once, as the server does.
func RenderToString[P any](component func(*Handle[P]) Render, props P) string {
	return component(&Handle[P]{props})().html
}
