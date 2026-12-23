//go:build !js

// Package dom is a stand-in for typed browser APIs. Shared components mention
// these types, so they must exist in native builds, but nothing calls them there.
package dom

type Event struct{}

func (Event) PreventDefault() { panic("dom: browser only") }

type Element struct{}

func ByID(id string) Element { panic("dom: browser only") }

func (Element) Value() string { panic("dom: browser only") }
func (Element) Select()       { panic("dom: browser only") }

type EventSource struct{}

func NewEventSource(url string) EventSource             { panic("dom: browser only") }
func (EventSource) On(name string, f func(data string)) { panic("dom: browser only") }
func (EventSource) Close()                              { panic("dom: browser only") }
