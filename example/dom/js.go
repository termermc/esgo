//go:build js

package dom

import "syscall/js"

type Event js.Value

//js:inline
//js:readonly
func (e Event) PreventDefault() { js.Value(e).Call("preventDefault") }

type Element js.Value

// ByID returns the element with an ID, which must exist.
//
//js:inline
//js:readonly
func ByID(id string) Element {
	return Element(js.Global().Get("document").Call("getElementById", id))
}

//js:inline
//js:readonly
func (e Element) Value() string { return js.Value(e).Get("value").String() }

//js:inline
func (e Element) Select() { js.Value(e).Call("select") }

type EventSource js.Value

//js:inline
//js:readonly
func NewEventSource(url string) EventSource {
	return EventSource(js.Global().Get("EventSource").New(url))
}

//js:inline
//js:readonly
func (s EventSource) On(name string, f func(data string)) {
	js.Value(s).Call("addEventListener", name, js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		f(e.Get("data").String())
		return nil
	}))
}

//js:inline
//js:readonly
func (s EventSource) Close() { js.Value(s).Call("close") }
