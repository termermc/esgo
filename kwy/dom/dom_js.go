//go:build js

package dom

import "syscall/js"

// Event is an event of an element.
type Event js.Value

//js:inline
//js:readonly
func (e Event) PreventDefault() { js.Value(e).Call("preventDefault") }

//js:inline
//js:readonly
func (e Event) StopPropagation() { js.Value(e).Call("stopPropagation") }

// Target returns the element that the handler is on.
//
//js:inline
//js:readonly
func (e Event) Target() Element { return Element(js.Value(e).Get("currentTarget")) }

// Key returns the key of a keyboard event, such as Enter.
//
//js:inline
//js:readonly
func (e Event) Key() string { return js.Value(e).Get("key").String() }

// Element is an element on the page.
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
func (e Element) SetValue(s string) { js.Value(e).Set("value", s) }

//js:inline
//js:readonly
func (e Element) Checked() bool { return js.Value(e).Get("checked").Bool() }

//js:inline
func (e Element) Focus() { js.Value(e).Call("focus") }

//js:inline
func (e Element) Select() { js.Value(e).Call("select") }

// ValidationMessage returns what the browser would say about the value of an input, or
// an empty string if it is valid.
//
//js:inline
//js:readonly
func (e Element) ValidationMessage() string {
	return js.Value(e).Get("validationMessage").String()
}

// SetCustomValidity tells the browser what else is wrong with an input. An empty string
// means that nothing is.
//
//js:inline
func (e Element) SetCustomValidity(s string) { js.Value(e).Call("setCustomValidity", s) }
