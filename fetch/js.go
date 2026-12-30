//go:build js

package fetch

import (
	"context"
	"errors"
	"iter"
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/esgo/weburl"
)

// Body is the body of a request. The zero value is none.
type Body struct {
	value       js.Value
	contentType string // if the browser does not know it
}

// Text returns a body with text.
func Text(s string) Body { return Body{value: js.ValueOf(s)} }

// Bytes returns a body with data. It has no Content-Type.
func Bytes(b []byte) Body {
	return Body{value: js.Global().Get("Uint8Array").Call("from", js.ValueOf(b))}
}

// Form returns a body like that of a form without files.
func Form(p weburl.SearchParams) Body { return Body{value: js.Value(p)} }

// Multipart returns a body like that of a form with files.
func Multipart(f FormData) Body { return Body{value: js.Value(f)} }

// Value returns a body from anything that the fetch function of browsers accepts, such as a
// File. It only exists in the browser.
func Value(v js.Value) Body { return Body{value: v} }

// FormData is the content of a form that can have files. It is made by NewFormData. A copy by
// assignment is still the same one.
type FormData js.Value

//js:inline
func NewFormData() FormData { return FormData(js.Global().Get("FormData").New()) }

// Append adds a field.
//
//js:inline
func (f FormData) Append(name, value string) { js.Value(f).Call("append", name, value) }

// AppendFile adds a file. contentType can be empty.
func (f FormData) AppendFile(name, filename, contentType string, data []byte) {
	bytes := js.Global().Get("Uint8Array").Call("from", js.ValueOf(data))
	blob := js.Global().Get("Blob").New([]any{bytes}, meta.Object(map[string]string{"type": contentType}))
	js.Value(f).Call("append", name, blob, filename)
}

// Headers has the headers of a response.
type Headers js.Value

// Get returns the value of a header, or an empty string if there is none. If there are
// several, they are separated by a comma and a space.
func (h Headers) Get(name string) string {
	v := js.Value(h).Call("get", name)
	if v.IsNull() {
		return ""
	}
	return v.String()
}

// Has reports whether there is a header.
//
//js:inline
//js:readonly
func (h Headers) Has(name string) bool { return js.Value(h).Call("has", name).Bool() }

// All returns the names in lower case and the values, sorted by name.
func (h Headers) All() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		entries := js.Value(h).Call("entries")
		for {
			next := entries.Call("next")
			if next.Get("done").Bool() {
				return
			}
			pair := next.Get("value")
			if !yield(pair.Index(0).String(), pair.Index(1).String()) {
				return
			}
		}
	}
}

// Response is the response to a request.
type Response struct {
	native js.Value
	method string
	ctx    context.Context
	abort  js.Value
	stop   func() bool // stops waiting for ctx
	used   bool        // Text or Bytes was called
	reader js.Value    // see Read
	closed bool
}

// Do sends a request, and waits for the status and headers of the response. As in net/http, a
// status such as 404 is not an error. See Response.Check. The request and reading the
// response stop when ctx is done.
func Do(ctx context.Context, r *Request) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	o := &r.Options
	abort := js.Global().Get("AbortController").New()
	options := map[string]any{"signal": abort.Get("signal")}
	set := func(name, value string) {
		if value != "" {
			options[name] = value
		}
	}
	method := r.Method
	if method == "" {
		method = "GET"
	}
	set("method", method)
	set("credentials", string(o.Credentials))
	set("mode", string(o.Mode))
	set("cache", string(o.Cache))
	set("redirect", string(o.Redirect))
	set("referrer", o.Referrer)
	set("referrerPolicy", string(o.ReferrerPolicy))
	set("integrity", o.Integrity)
	set("priority", string(o.Priority))
	if o.KeepAlive {
		options["keepalive"] = true
	}
	headers := map[string]string{}
	typed := r.Body.contentType == ""
	for name, value := range o.Header {
		headers[name] = value
		typed = typed || strings.ToLower(name) == "content-type"
	}
	if !typed {
		headers["Content-Type"] = r.Body.contentType
	}
	options["headers"] = meta.Object(headers)
	if !r.Body.value.IsUndefined() {
		options["body"] = r.Body.value
	}
	stop := context.AfterFunc(ctx, func() { abort.Call("abort") })
	native, err := meta.Await(meta.As[meta.Promise[js.Value]](js.Global().Call("fetch", r.URL, meta.Object(options))))
	if err != nil {
		stop()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, &Error{method, r.URL, err.Error()}
	}
	return &Response{native: native, method: method, ctx: ctx, abort: abort, stop: stop}, nil
}

// Status returns the status, such as 200.
//
//js:inline
//js:readonly
func (r *Response) Status() int { return r.native.Get("status").Int() }

// StatusText returns the text after the status. It is empty with HTTP/2 and later.
//
//js:inline
//js:readonly
func (r *Response) StatusText() string { return r.native.Get("statusText").String() }

// URL returns the URL of the response, after redirects.
//
//js:inline
//js:readonly
func (r *Response) URL() string { return r.native.Get("url").String() }

// Redirected reports whether the response is that of a redirect.
//
//js:inline
//js:readonly
func (r *Response) Redirected() bool { return r.native.Get("redirected").Bool() }

// Type says how much of the response the page can see.
//
//js:inline
//js:readonly
func (r *Response) Type() Type { return Type(r.native.Get("type").String()) }

// Header returns the headers.
//
//js:inline
//js:readonly
func (r *Response) Header() Headers { return Headers(r.native.Get("headers")) }

// Text reads the whole body as UTF-8.
func (r *Response) Text() (string, error) {
	v, err := r.whole("text")
	if err != nil {
		return "", err
	}
	return v.String(), nil
}

// Bytes reads the whole body.
func (r *Response) Bytes() ([]byte, error) {
	v, err := r.whole("arrayBuffer")
	if err != nil {
		return nil, err
	}
	return bytes(js.Global().Get("Uint8Array").New(v)), nil
}

func bytes(v js.Value) []byte { return meta.As[[]byte](js.Global().Get("Array").Call("from", v)) }

func (r *Response) whole(method string) (js.Value, error) {
	if r.closed || r.used || !r.reader.IsUndefined() {
		return js.Undefined(), errRead
	}
	r.used = true
	v, err := meta.Await(meta.As[meta.Promise[js.Value]](r.native.Call(method)))
	r.stop()
	return v, r.failed(err)
}

// Read returns the next part of the body as soon as there is one, for responses that take
// long. done is set at the end, when there is no more data.
func (r *Response) Read() (data []byte, done bool, err error) {
	if r.closed || r.used {
		return nil, true, errRead
	}
	if r.reader.IsUndefined() {
		body := r.native.Get("body")
		if body.IsNull() {
			r.stop()
			return nil, true, nil
		}
		r.reader = body.Call("getReader")
	}
	next, err := meta.Await(meta.As[meta.Promise[js.Value]](r.reader.Call("read")))
	if err != nil {
		r.stop()
		return nil, true, r.failed(err)
	}
	if next.Get("done").Bool() {
		r.stop()
		return nil, true, nil
	}
	return bytes(next.Get("value")), false, nil
}

// failed returns the error of reading the body.
func (r *Response) failed(err error) error {
	if err == nil {
		return nil
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if r.closed {
		return errRead
	}
	return &Error{r.method, r.URL(), err.Error()}
}

var errRead = errors.New("fetch: the response was already read or closed")

// Close stops the response. It does nothing if it was read to its end.
func (r *Response) Close() {
	r.closed = true
	r.stop()
	r.abort.Call("abort")
}
