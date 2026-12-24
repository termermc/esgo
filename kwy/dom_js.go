//go:build js

package kwy

import (
	"strings"
	"syscall/js"
)

func document() js.Value { return js.Global().Get("document") }

func listen(target js.Value, name string, f func(e js.Value)) {
	target.Call("addEventListener", name, js.FuncOf(func(_ js.Value, args []js.Value) any {
		f(args[0])
		return nil
	}))
}

func newComment(text string) js.Value { return document().Call("createComment", text) }

func newFragment() js.Value { return document().Call("createDocumentFragment") }

func isComment(n js.Value) bool { return n.Get("nodeType").Int() == 8 }

func isElement(n js.Value) bool { return n.Get("nodeType").Int() == 1 }

// marked reports whether n is the comment that starts a range of some kind.
func marked(n js.Value, kind string) bool {
	return isComment(n) && strings.HasPrefix(n.Get("data").String()+" ", "["+kind+" ")
}

// isMark reports whether the text of a comment starts a range of any kind.
func isMark(data string) bool {
	return strings.HasPrefix(data, "[") && (len(data) == 2 || len(data) > 2 && data[2:3] == " ")
}

// endOf returns the comment that ends the range that starts at a comment.
func endOf(start js.Value) js.Value {
	depth := 0
	for n := start; !n.IsNull(); n = n.Get("nextSibling") {
		if !isComment(n) {
			continue
		}
		data := n.Get("data").String()
		if isMark(data) {
			depth++
		} else if data == "]" {
			depth--
			if depth == 0 {
				return n
			}
		}
	}
	panic("the HTML has no end for " + start.Get("data").String())
}

// fields returns the parts of a mark after its kind. The last one is not decoded
// if it is JSON.
func fields(mark js.Value, count int) []string {
	_, rest, _ := strings.Cut(mark.Get("data").String(), " ")
	var out []string
	for range count {
		part, after, _ := strings.Cut(rest, " ")
		out = append(out, unescape(part))
		rest = after
	}
	return append(out, rest)
}

// moveRange puts the nodes from first to last before another node.
func moveRange(first, last, parent, before js.Value) {
	for n := first; ; {
		next := n.Get("nextSibling")
		parent.Call("insertBefore", n, before)
		if n.Equal(last) {
			return
		}
		n = next
	}
}

// removeBetween removes the nodes between two others.
func removeBetween(start, end js.Value) {
	for n := start.Get("nextSibling"); !n.Equal(end); n = start.Get("nextSibling") {
		n.Call("remove")
	}
}

// elementsIn returns the elements between two nodes.
func elementsIn(start, end js.Value) []js.Value {
	var out []js.Value
	for n := start.Get("nextSibling"); !n.Equal(end); n = n.Get("nextSibling") {
		if isElement(n) {
			out = append(out, n)
		}
	}
	return out
}

// whenVisible calls f once any of the elements between two nodes is near the
// screen. The returned function cancels it.
func whenVisible(start, end js.Value, f func()) (cancel func()) {
	elements := elementsIn(start, end)
	if len(elements) == 0 {
		elements = []js.Value{start.Get("parentNode")}
	}
	var observer js.Value
	observer = js.Global().Get("IntersectionObserver").New(js.FuncOf(func(_ js.Value, args []js.Value) any {
		if args[0].Call("some", js.FuncOf(func(_ js.Value, args []js.Value) any { return args[0].Get("isIntersecting") })).Bool() {
			observer.Call("disconnect")
			f()
		}
		return nil
	}), js.Global().Get("JSON").Call("parse", `{"rootMargin":"200px"}`))
	for _, el := range elements {
		observer.Call("observe", el)
	}
	return func() { observer.Call("disconnect") }
}

type values struct{ v js.Value } // URLSearchParams or FormData

func (v values) get(name string) string {
	if v.v.IsUndefined() {
		return ""
	}
	value := v.v.Call("get", name)
	if value.IsNull() || !value.Get("size").IsUndefined() {
		return "" // missing, or a file
	}
	return value.String()
}

func (v values) encode() string {
	if v.v.IsUndefined() {
		return ""
	}
	return v.v.Call("toString").String()
}

func escape(s string) string { return js.Global().Call("encodeURIComponent", s).String() }

func parseQuery(query string) values {
	return values{js.Global().Get("URLSearchParams").New(query)}
}

func unescape(s string) (out string) {
	defer func() {
		if recover() != nil {
			out = s
		}
	}()
	return js.Global().Call("decodeURIComponent", s).String()
}

type request struct{}
