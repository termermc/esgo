//go:build js

package dom

import "syscall/js"

type Event js.Value

//js:inline
func (e Event) PreventDefault() { js.Value(e).Call("preventDefault") }

type Element js.Value

//js:inline
func (e Element) Value() string { return js.Value(e).Get("value").String() }

//js:inline
func (e Element) Select() { js.Value(e).Call("select") }

type EventSource js.Value

//js:inline
func NewEventSource(url string) EventSource {
	return EventSource(js.Global().Get("EventSource").New(url))
}

//js:inline
func (s EventSource) On(name string, f func(data string)) {
	js.Value(s).Call("addEventListener", name, js.FuncOf(func(_ js.Value, args []js.Value) any {
		f(args[0].Get("data").String())
		return nil
	}))
}

//js:inline
func (s EventSource) Close() { js.Value(s).Call("close") }
