//go:build !js

// Package dom has typed versions of browser APIs. Components that also render on
// a server mention these types, so they exist in native builds, but their methods
// panic there.
package dom

import (
	"context"
	"errors"
)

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

func (Element) ShowModal()          { panic("dom: browser only") }
func (Element) Close(result string) { panic("dom: browser only") }
func (Element) ReturnValue() string { panic("dom: browser only") }
func (Element) Files() []File       { panic("dom: browser only") }

func Dispatch[T any](el Element, name string, detail T) bool { panic("dom: browser only") }
func Detail[T any](e Event) T                                { panic("dom: browser only") }

type File struct{}

func (File) Name() string { panic("dom: browser only") }
func (File) Size() int    { panic("dom: browser only") }
func (File) Type() string { panic("dom: browser only") }
func (File) Body() Body   { panic("dom: browser only") }

type Body struct{}

func Text(s string) Body { panic("dom: browser only") }

type FormData struct{}

func NewFormData() FormData                  { panic("dom: browser only") }
func (FormData) Add(name, value string)      { panic("dom: browser only") }
func (FormData) AddFile(name string, f File) { panic("dom: browser only") }
func (FormData) Body() Body                  { panic("dom: browser only") }

type Request struct {
	Method   string
	URL      string
	Header   map[string]string
	Body     Body
	Progress func(sent, total int)
}

type Response struct {
	Status int
	Text   string
}

func (*Response) Header(name string) string { panic("dom: browser only") }

var ErrNetwork = errors.New("the server could not be reached")

func Fetch(ctx context.Context, r *Request) (*Response, error) { panic("dom: browser only") }
