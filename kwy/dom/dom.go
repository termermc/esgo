//go:build !js

// Package dom has typed versions of browser APIs. Components that also render on
// a server mention these types, so they exist in native builds, but their methods
// panic there.
package dom

type Event struct{}

func (Event) PreventDefault()  { panic("dom: browser only") }
func (Event) StopPropagation() { panic("dom: browser only") }
func (Event) Target() Element  { panic("dom: browser only") }
func (Event) Key() string      { panic("dom: browser only") }

type Element struct{}

func ByID(id string) Element { panic("dom: browser only") }

func (Element) Value() string     { panic("dom: browser only") }
func (Element) SetValue(s string) { panic("dom: browser only") }
func (Element) Checked() bool     { panic("dom: browser only") }
func (Element) Focus()            { panic("dom: browser only") }
func (Element) Select()           { panic("dom: browser only") }

func (Element) ValidationMessage() string  { panic("dom: browser only") }
func (Element) SetCustomValidity(s string) { panic("dom: browser only") }
