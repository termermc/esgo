//go:build js

package dom

import (
	"context"
	"errors"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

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

// ShowModal opens a dialog in front of the page, which cannot be used until it closes.
// The dialog gets the events cancel, if the user presses Escape, and close.
//
//js:inline
func (e Element) ShowModal() { js.Value(e).Call("showModal") }

// Close closes a dialog. Its ReturnValue is then result.
//
//js:inline
func (e Element) Close(result string) { js.Value(e).Call("close", result) }

// ReturnValue returns what a dialog was closed with, which is the value of the button if
// a form with the method "dialog" closed it. After Escape, it is still the one from before.
//
//js:inline
//js:readonly
func (e Element) ReturnValue() string { return js.Value(e).Get("returnValue").String() }

// Files returns the files that the user chose in an input.
func (e Element) Files() []File {
	var files []File
	list := js.Value(e).Get("files")
	for i := range list.Length() {
		files = append(files, File(list.Index(i)))
	}
	return files
}

// Dispatch sends an event to an element and those around it, and returns after their
// handlers have started. It reports whether none of them called PreventDefault before
// it waited for something. Handlers get detail with Detail.
func Dispatch[T any](el Element, name string, detail T) bool {
	options := meta.Object(map[string]any{"bubbles": true, "cancelable": true, "detail": js.ValueOf(detail)})
	return js.Value(el).Call("dispatchEvent", js.Global().Get("CustomEvent").New(name, options)).Bool()
}

// Detail returns the detail of an event from Dispatch, which must have the type T. Other
// JavaScript can only use strings, numbers, and booleans.
//
//js:inline
//js:readonly
func Detail[T any](e Event) T { return meta.As[T](js.Value(e).Get("detail")) }

// File is a file that the user chose.
type File js.Value

//js:inline
//js:readonly
func (f File) Name() string { return js.Value(f).Get("name").String() }

// Size returns the number of bytes.
//
//js:inline
//js:readonly
func (f File) Size() int { return js.Value(f).Get("size").Int() }

// Type returns the media type that the browser guessed from the name, or an empty string.
//
//js:inline
//js:readonly
func (f File) Type() string { return js.Value(f).Get("type").String() }

// Body is the body of a request.
type Body js.Value

// Text returns a body with text.
//
//js:inline
func Text(s string) Body { return Body(js.ValueOf(s)) }

// Body returns a body that is only the content of the file.
//
//js:inline
func (f File) Body() Body { return Body(js.Value(f)) }

// FormData is a body like that of a form with files.
type FormData js.Value

//js:inline
func NewFormData() FormData { return FormData(js.Global().Get("FormData").New()) }

//js:inline
func (d FormData) Add(name, value string) { js.Value(d).Call("append", name, value) }

//js:inline
func (d FormData) AddFile(name string, f File) { js.Value(d).Call("append", name, js.Value(f)) }

//js:inline
func (d FormData) Body() Body { return Body(js.Value(d)) }

// Request is a request to a server.
type Request struct {
	Method string // GET if empty
	URL    string
	Header map[string]string
	Body   Body
	// Progress is called while the body is sent, with the number of bytes so far and in
	// total. For another site, this makes the browser ask it for permission first.
	Progress func(sent, total int)
}

// Response is what a server responded.
type Response struct {
	Status int
	Text   string
	native js.Value
}

// Header returns a header, or an empty string.
func (r *Response) Header(name string) string {
	if v := r.native.Call("getResponseHeader", name); !v.IsNull() {
		return v.String()
	}
	return ""
}

// ErrNetwork is the error of a request without a response. Browsers do not say why.
var ErrNetwork = errors.New("the server could not be reached")

// Fetch sends a request, and waits for the whole response. Like in net/http, a response
// with a status such as 404 is not an error. When ctx is done, the request stops, and the
// error is that of ctx.
func Fetch(ctx context.Context, r *Request) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Unlike fetch, this tells how much was sent.
	x := js.Global().Get("XMLHttpRequest").New()
	method := r.Method
	if method == "" {
		method = "GET"
	}
	x.Call("open", method, r.URL)
	for name, value := range r.Header {
		x.Call("setRequestHeader", name, value)
	}
	if r.Progress != nil {
		x.Get("upload").Set("onprogress", js.FuncOf(func(_ js.Value, args []js.Value) any {
			r.Progress(args[0].Get("loaded").Int(), args[0].Get("total").Int())
			return nil
		}))
	}
	done := make(chan struct{})
	x.Set("onloadend", js.FuncOf(func(js.Value, []js.Value) any {
		close(done)
		return nil
	}))
	stop := context.AfterFunc(ctx, func() { x.Call("abort") })
	x.Call("send", js.Value(r.Body))
	<-done
	stop()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	status := x.Get("status").Int()
	if status == 0 {
		return nil, ErrNetwork
	}
	return &Response{status, x.Get("responseText").String(), x}, nil
}
