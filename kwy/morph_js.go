//go:build js

package kwy

import (
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

func asPointer[T any](v js.Value) *T { return meta.As[*T](v) }

// unit is a DOM node, or a range of them between two marks.
type unit struct {
	first, last js.Value
	kind        string // units with the same kind can become each other
	used        bool
}

func unitsOf(n, end js.Value) []*unit {
	var out []*unit
	for !n.Equal(end) {
		u := &unit{first: n, last: n}
		switch {
		case isElement(n):
			key := n.Get("id").String()
			if key == "" {
				if k := n.Call("getAttribute", "data-kwy-key"); !k.IsNull() {
					key = k.String()
				}
			}
			u.kind = "<" + n.Get("localName").String() + " " + key
		case !isComment(n):
			u.kind = "text"
		case strings.HasPrefix(n.Get("data").String(), "kwy:"):
			u.last = endOf(n)
			switch {
			case marked(n, "i"):
				f := fields(n, 4)
				u.kind = "island " + f[2] + " " + f[3]
			case marked(n, "f"):
				f := fields(n, 3)
				u.kind = "frame " + f[2]
				if f[2] == "" {
					path, _ := split(f[3])
					u.kind += " " + path
				}
			default:
				u.kind = n.Get("data").String()
			}
		default:
			u.kind = "comment"
		}
		out = append(out, u)
		n = u.last.Get("nextSibling")
	}
	return out
}

// morph changes the DOM nodes from n up to end so that they are like those from
// next up to nextEnd, which it may use. It keeps nodes that can stay, so that
// focus, text in inputs, scroll positions, and islands are not lost.
func morph(parent, n, end, next, nextEnd js.Value) {
	olds, news := unitsOf(n, end), unitsOf(next, nextEnd)
	byKind := map[string][]*unit{}
	for _, u := range olds {
		byKind[u.kind] = append(byKind[u.kind], u)
	}
	matches := make([]*unit, len(news))
	for i, u := range news {
		if list := byKind[u.kind]; len(list) > 0 && canChange(list[0], u) {
			matches[i] = list[0]
			list[0].used = true
			byKind[u.kind] = list[1:]
		}
	}
	for _, u := range olds {
		if !u.used {
			moveRange(u.first, u.last, newFragment(), js.Null())
		}
	}
	at := end
	// From the end, so that at is always a node that stays.
	for i := len(news) - 1; i >= 0; i-- {
		u := news[i]
		if old := matches[i]; old != nil {
			change(old, u)
			u = old
		}
		if !u.last.Get("nextSibling").Equal(at) || !u.last.Get("parentNode").Equal(parent) {
			moveRange(u.first, u.last, parent, at)
		}
		at = u.first
	}
}

// canChange reports whether old can become u, given that they are the same kind.
func canChange(old, u *unit) bool {
	switch {
	case isElement(u.first):
		switch u.first.Get("localName").String() {
		case "script", "style", "template":
			return old.first.Call("isEqualNode", u.first).Bool()
		}
	case marked(u.first, "i"):
		// Before its code has loaded, an island is only HTML.
		is := old.first.Get("kwy")
		return !is.IsUndefined() && asIsland(is).root != nil
	case marked(u.first, "f"):
		return !old.first.Get("kwy").IsUndefined()
	}
	return true
}

func change(old, u *unit) {
	a, b := old.first, u.first
	switch {
	case isElement(a):
		switch a.Get("localName").String() {
		case "script", "style", "template":
			return
		}
		changeAttrs(a, b)
		morph(a, a.Get("firstChild"), js.Null(), b.Get("firstChild"), js.Null())
	case marked(a, "i"):
		from := &IslandRoot{}
		from.start, from.end = b, u.last
		from.read()
		asIsland(a.Get("kwy")).receive(from)
	case marked(a, "f"):
		asPointer[FrameHandle](a.Get("kwy")).receive(b, u.last)
	case marked(a, "c"), marked(a, "s"):
		morph(a.Get("parentNode"), a.Get("nextSibling"), old.last, b.Get("nextSibling"), u.last)
	default:
		if !a.Get("data").Equal(b.Get("data")) {
			a.Set("data", b.Get("data"))
		}
	}
}

func changeAttrs(a, b js.Value) {
	names := meta.As[[]string](a.Call("getAttributeNames"))
	for _, name := range names {
		if b.Call("hasAttribute", name).Bool() {
			continue
		}
		if name == "open" {
			if tag := a.Get("localName").String(); tag == "details" || tag == "dialog" {
				continue // the user opened it
			}
		}
		a.Call("removeAttribute", name)
	}
	for _, name := range meta.As[[]string](b.Call("getAttributeNames")) {
		if value := b.Call("getAttribute", name); !a.Call("getAttribute", name).Equal(value) {
			a.Call("setAttribute", name, value)
		}
	}
}
