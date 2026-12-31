//go:build js

package fetch

import (
	"context"
	"errors"
	"iter"
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/dom"
	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/esgo/weburl"
)

// Body is the body of a request. The zero value is none.
//
// If the browser does not know its Content-Type, it is an object with text and contentType.
type Body js.Value

// Text returns a body with text.
//
//js:inline
func Text(s string) Body { return Body(js.ValueOf(s)) }

// typed returns a body with text that has another Content-Type.
func typed(text, contentType string) Body {
	return Body(meta.Object(map[string]string{"text": text, "contentType": contentType}))
}

// Bytes returns a body with data. It has no Content-Type.
func Bytes(b []byte) Body {
	return Body(js.Global().Get("Uint8Array").Call("from", js.ValueOf(b)))
}

// Form returns a body like that of a form without files.
//
//js:inline
func Form(p weburl.SearchParams) Body { return Body(js.Value(p)) }

// Multipart returns a body like that of a form with files.
//
//js:inline
func Multipart(f FormData) Body { return Body(js.Value(f)) }

// File returns a body that is only the content of a file. Its Content-Type is the type of the
// file.
//
//js:inline
func File(f dom.File) Body { return Body(js.Value(f)) }

// Value returns a body from anything that the fetch function of browsers accepts, such as a
// File. It only exists in the browser.
//
//js:inline
func Value(v js.Value) Body { return Body(v) }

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

// AppendChosen adds a file that the user chose.
//
//js:inline
func (f FormData) AppendChosen(name string, file dom.File) {
	js.Value(f).Call("append", name, js.Value(file))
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
//
//js:inline
func Do(ctx context.Context, r *Request) (*Response, error) {
	return send(ctx, r.URL, meta.Object(map[string]any{
		"method":         meta.OmitZero(r.Method),
		"body":           meta.OmitZero(r.Body),
		"headers":        meta.OmitZero(r.Options.Header),
		"credentials":    meta.OmitZero(r.Options.Credentials),
		"mode":           meta.OmitZero(r.Options.Mode),
		"cache":          meta.OmitZero(r.Options.Cache),
		"redirect":       meta.OmitZero(r.Options.Redirect),
		"referrer":       meta.OmitZero(r.Options.Referrer),
		"referrerPolicy": meta.OmitZero(r.Options.ReferrerPolicy),
		"integrity":      meta.OmitZero(r.Options.Integrity),
		"keepalive":      meta.OmitZero(r.Options.KeepAlive),
		"priority":       meta.OmitZero(r.Options.Priority),
	}))
}

// send does the part of Do that is the same for all requests. options is for the fetch
// function of browsers, and is changed.
func send(ctx context.Context, url string, options js.Value) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	method := "GET"
	if m := options.Get("method"); !m.IsUndefined() {
		method = m.String()
	}
	body := options.Get("body")
	if !body.IsUndefined() && !body.Get("contentType").IsUndefined() {
		options.Set("body", body.Get("text"))
		setType(options, body.Get("contentType"))
	}
	abort := js.Global().Get("AbortController").New()
	options.Set("signal", abort.Get("signal"))
	stop := context.AfterFunc(ctx, func() { abort.Call("abort") })
	native, err := meta.Await(meta.As[meta.Promise[js.Value]](js.Global().Call("fetch", url, options)))
	if err != nil {
		stop()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return nil, &Error{method, url, err.Error()}
	}
	return &Response{native: native, method: method, ctx: ctx, abort: abort, stop: stop}, nil
}

// setType sets the Content-Type unless the headers in options have one. They are a copy of
// the caller's.
func setType(options, contentType js.Value) {
	if options.Get("headers").IsUndefined() {
		options.Set("headers", meta.Object(map[string]string{}))
	}
	headers := options.Get("headers")
	for _, name := range meta.As[[]string](js.Global().Get("Object").Call("keys", headers)) {
		if strings.ToLower(name) == "content-type" {
			return
		}
	}
	headers.Set("Content-Type", contentType)
}

// Upload is like Do, but calls progress while the body is sent, with the number of bytes so
// far and in total. It returns after the whole response has arrived.
//
// Of the options, it only uses Header and CredentialsInclude. The Type of the response is
// always TypeDefault, and Redirected is always false. For another origin, the browser always
// asks its server for permission first.
func Upload(ctx context.Context, r *Request, progress func(sent, total int)) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	method := r.Method
	if method == "" {
		method = "GET"
	}
	body := js.Value(r.Body)
	if m := strings.ToUpper(method); !body.IsUndefined() && (m == "GET" || m == "HEAD") {
		return nil, &Error{method, r.URL, "a request with this method cannot have a body"} // XMLHttpRequest ignores it
	}
	// The fetch function of browsers cannot tell how much was sent.
	x := js.Global().Get("XMLHttpRequest").New()
	if err := prepare(x, method, r); err != nil {
		return nil, &Error{method, r.URL, err.Error()}
	}
	x.Get("upload").Set("onprogress", js.FuncOf(func(_ js.Value, args []js.Value) any {
		progress(args[0].Get("loaded").Int(), args[0].Get("total").Int())
		return nil
	}))
	done := make(chan struct{})
	x.Set("onloadend", js.FuncOf(func(js.Value, []js.Value) any {
		close(done)
		return nil
	}))
	stop := context.AfterFunc(ctx, func() { x.Call("abort") })
	if !body.IsUndefined() && !body.Get("contentType").IsUndefined() {
		body = body.Get("text")
	}
	x.Call("send", body)
	<-done
	stop()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	status := x.Get("status").Int()
	if status == 0 {
		return nil, &Error{method, r.URL, "Failed to send"}
	}
	content := x.Get("response")
	if status == 204 || status == 205 || status == 304 {
		content = js.Null() // these cannot have one
	}
	headers := js.Global().Get("Headers").New()
	for line := range strings.SplitSeq(x.Call("getAllResponseHeaders").String(), "\r\n") {
		if name, value, ok := strings.Cut(line, ": "); ok {
			headers.Call("append", name, value)
		}
	}
	native := js.Global().Get("Response").New(content, meta.Object(map[string]any{
		"status":     status,
		"statusText": x.Get("statusText"),
		"headers":    headers,
	}))
	js.Global().Get("Object").Call("defineProperty", native, "url", meta.Object(map[string]any{"value": x.Get("responseURL")}))
	return &Response{native: native, method: method, ctx: ctx, abort: x, stop: stop}, nil
}

// prepare opens a request for Upload. The exceptions of the browser are errors.
func prepare(x js.Value, method string, r *Request) (err error) {
	defer func() {
		if e, ok := recover().(error); ok {
			err = e
		}
	}()
	x.Call("open", method, r.URL)
	x.Set("responseType", "blob")
	x.Set("withCredentials", r.Options.Credentials == CredentialsInclude)
	typed := false
	for name, value := range r.Options.Header {
		x.Call("setRequestHeader", name, value)
		typed = typed || strings.ToLower(name) == "content-type"
	}
	if body := js.Value(r.Body); !typed && !body.IsUndefined() && !body.Get("contentType").IsUndefined() {
		x.Call("setRequestHeader", "Content-Type", body.Get("contentType"))
	}
	return nil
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
