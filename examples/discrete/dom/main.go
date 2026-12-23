//go:build js

package main

import "syscall/js"

// Defined as js.Value, not as a struct containing one, so that it is the bare
// JavaScript object in the output.
type Element js.Value

//js:inline
func Create(tag string) Element {
	return Element(js.Global().Get("document").Call("createElement", tag))
}

//js:inline
func (e Element) SetText(s string) { js.Value(e).Set("textContent", s) }

//js:inline
func (e Element) Append(child Element) { js.Value(e).Call("append", js.Value(child)) }

//js:inline
func (e Element) OnClick(f func()) {
	js.Value(e).Call("addEventListener", "click", js.FuncOf(func(js.Value, []js.Value) any {
		f()
		return nil
	}))
}

func main() {
	list := Create("ul")
	for _, name := range []string{"one", "two"} {
		item := Create("li")
		item.SetText(name)
		item.OnClick(func() { println("clicked " + name) })
		list.Append(item)
	}
	Element(js.Global().Get("document").Get("body")).Append(list)
}
