//go:build !js

package ui

import (
	"html"
	"strings"

	"pkg.termer.net/esgo/meta"
)

type instance struct {
	render Render
}

func (in *instance) update() meta.Promise[struct{}] { panic("ui: browser only") }
func (in *instance) onMounted(f func())             {}
func (in *instance) onCleanup(f func())             {}

func keep[P any](in *instance, h *Handle[P]) {}
func setProps[P any](in *instance, props *P) {}

// Submit sends a mutation to the server, and updates Props with the response.
//
//js:async
func (h *Handle[P]) Submit(method, url string) error { panic("ui: browser only") }

// RenderToString renders a component once, as the server does.
func RenderToString[P any](setup func(*Handle[P]) Render, props P) string {
	var b strings.Builder
	write(&b, Component(setup, props))
	return b.String()
}

func write(b *strings.Builder, n Node) {
	switch {
	case n.component != nil:
		in := &instance{}
		n.component.start(in)
		write(b, in.render())
		return
	case n.tag == "#text":
		b.WriteString(html.EscapeString(n.text))
		return
	case n.tag != "":
		b.WriteString("<" + n.tag)
		for _, a := range n.attrs {
			b.WriteString(" " + a.name + `="` + html.EscapeString(a.value) + `"`)
		}
		b.WriteString(">")
	}
	for _, kid := range n.kids {
		write(b, kid)
	}
	switch n.tag {
	case "", "br", "hr", "img", "input", "link", "meta":
		// These have no end tag.
	default:
		b.WriteString("</" + n.tag + ">")
	}
}

func current[F any](f F) F { return f }
