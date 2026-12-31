//go:build !js

package fetch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"io"
	"iter"
	"maps"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"

	"golang.org/x/text/encoding/unicode"

	"pkg.termer.net/esgo/dom"
	"pkg.termer.net/esgo/weburl"
)

// Body is the body of a request. The zero value is none.
type Body struct {
	data        []byte
	set         bool
	contentType string
}

// Text returns a body with text.
func Text(s string) Body { return Body{[]byte(s), true, "text/plain;charset=UTF-8"} }

// typed returns a body with text that has another Content-Type.
func typed(text, contentType string) Body { return Body{[]byte(text), true, contentType} }

// Bytes returns a body with data. It has no Content-Type.
func Bytes(b []byte) Body { return Body{slices.Clone(b), true, ""} }

// Form returns a body like that of a form without files.
func Form(p weburl.SearchParams) Body {
	return Body{[]byte(p.String()), true, "application/x-www-form-urlencoded;charset=UTF-8"}
}

// Multipart returns a body like that of a form with files.
func Multipart(f FormData) Body {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range *f.parts {
		h := textproto.MIMEHeader{}
		disposition := `form-data; name="` + escape(p.name) + `"`
		if p.file {
			disposition += `; filename="` + escape(p.filename) + `"`
			h.Set("Content-Type", p.contentType)
		}
		h.Set("Content-Disposition", disposition)
		part, _ := w.CreatePart(h) // writing to a buffer does not fail
		part.Write(p.data)
	}
	w.Close()
	return Body{b.Bytes(), true, w.FormDataContentType()}
}

// escape escapes a name as browsers do.
var escape = strings.NewReplacer("\r\n", "%0D%0A", "\r", "%0D%0A", "\n", "%0D%0A", `"`, "%22").Replace

// File returns a body that is only the content of a file. Its Content-Type is the type of the
// file. It panics natively, where there are no such files.
func File(f dom.File) Body { panic("fetch: File only works in browsers") }

// FormData is the content of a form that can have files. It is made by NewFormData. A copy by
// assignment is still the same one.
type FormData struct{ parts *[]part }

type part struct {
	name, filename, contentType string
	file                        bool
	data                        []byte
}

func NewFormData() FormData { return FormData{new([]part)} }

// Append adds a field.
func (f FormData) Append(name, value string) {
	// Forms always have this kind of line end.
	value = strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n"), "\n", "\r\n")
	*f.parts = append(*f.parts, part{name: name, data: []byte(value)})
}

// AppendFile adds a file. contentType can be empty.
func (f FormData) AppendFile(name, filename, contentType string, data []byte) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	*f.parts = append(*f.parts, part{name, filename, strings.ToLower(contentType), true, slices.Clone(data)})
}

// AppendChosen adds a file that the user chose. It panics natively, where there are no such
// files.
func (f FormData) AppendChosen(name string, file dom.File) {
	panic("fetch: FormData.AppendChosen only works in browsers")
}

// Headers has the headers of a response.
type Headers struct{ h http.Header }

// Get returns the value of a header, or an empty string if there is none. If there are
// several, they are separated by a comma and a space.
func (h Headers) Get(name string) string { return strings.Join(h.h.Values(name), ", ") }

// Has reports whether there is a header.
func (h Headers) Has(name string) bool { return len(h.h.Values(name)) > 0 }

// All returns the names in lower case and the values, sorted by name.
func (h Headers) All() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		for _, name := range slices.Sorted(maps.Keys(h.h)) {
			values := h.h[name]
			if name != "Set-Cookie" { // its values can have commas
				values = []string{strings.Join(values, ", ")}
			}
			for _, v := range values {
				if !yield(strings.ToLower(name), v) {
					return
				}
			}
		}
	}
}

// Response is the response to a request.
type Response struct {
	native     *http.Response
	method     string
	redirected bool
	ctx        context.Context
	used       bool // Text or Bytes was called
	reading    bool // Read was called
	ended      bool // Read got everything
	closed     bool
}

// Do sends a request, and waits for the status and headers of the response. As in net/http, a
// status such as 404 is not an error. See Response.Check. The request and reading the
// response stop when ctx is done.
func Do(ctx context.Context, r *Request) (*Response, error) { return do(ctx, r, nil) }

// Upload is like Do, but calls progress while the body is sent, with the number of bytes so
// far and in total. In browsers, it returns after the whole response has arrived.
//
// Of the options, browsers only use Header and CredentialsInclude for it. The Type of the
// response is always TypeDefault there, and Redirected is always false.
func Upload(ctx context.Context, r *Request, progress func(sent, total int)) (*Response, error) {
	p := &counter{f: progress, total: len(r.Body.data)}
	defer p.stop()
	return do(ctx, r, p)
}

// counter tells how much of a body was sent. net/http reads bodies in other goroutines, and
// possibly after it has returned the response.
type counter struct {
	mu          sync.Mutex
	f           func(sent, total int)
	sent, total int
	stopped     bool
}

func (c *counter) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stopped = true
}

// body returns a new reader for the body, which can be sent again after a redirect.
func (c *counter) body(data []byte) io.ReadCloser {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sent = 0
	return io.NopCloser(&counted{bytes.NewReader(data), c})
}

type counted struct {
	r *bytes.Reader
	c *counter
}

func (r *counted) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	if n > 0 && !r.c.stopped {
		r.c.sent += n
		r.c.f(r.c.sent, r.c.total)
	}
	return n, err
}

// do sends a request. progress can be nil.
func do(ctx context.Context, r *Request, progress *counter) (*Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	method := r.Method
	if method == "" {
		method = http.MethodGet
	}
	// Browsers write these in upper case, but no others.
	if m := strings.ToUpper(method); slices.Contains([]string{"DELETE", "GET", "HEAD", "OPTIONS", "POST", "PUT"}, m) {
		method = m
	}
	fail := func(err error) (*Response, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e, ok := errors.AsType[*url.Error](err); ok {
			err = e.Err // it also has the method and the URL
		}
		return nil, &Error{method, r.URL, err.Error()}
	}
	var body io.Reader
	if r.Body.set {
		if method == http.MethodGet || method == http.MethodHead {
			return fail(errors.New("a request with this method cannot have a body"))
		}
		body = bytes.NewReader(r.Body.data)
	}
	u, err := weburl.Parse(r.URL)
	if err != nil {
		return fail(err)
	}
	if u.Protocol() != "http:" && u.Protocol() != "https:" {
		return fail(errors.New("unknown scheme " + u.Protocol()))
	}
	if u.Username() != "" || u.Password() != "" {
		return fail(errors.New("the URL has a name or a password"))
	}
	req, err := http.NewRequestWithContext(ctx, method, u.Href(), body)
	if err != nil {
		return fail(err)
	}
	if progress != nil && len(r.Body.data) > 0 {
		req.Body = progress.body(r.Body.data) // the length is already set
		req.GetBody = func() (io.ReadCloser, error) { return progress.body(r.Body.data), nil }
	}
	if r.Body.contentType != "" {
		req.Header.Set("Content-Type", r.Body.contentType)
	}
	for name, value := range r.Options.Header {
		req.Header.Set(name, value)
	}
	redirected := false
	client := http.Client{CheckRedirect: func(_ *http.Request, via []*http.Request) error {
		switch r.Options.Redirect {
		case RedirectManual:
			return http.ErrUseLastResponse
		case RedirectError:
			return errors.New("there was a redirect")
		}
		if len(via) > 20 {
			return errors.New("there were more than 20 redirects")
		}
		redirected = true
		return nil
	}}
	native, err := client.Do(req)
	if err != nil {
		return fail(err)
	}
	if r.Options.Integrity != "" {
		data, err := io.ReadAll(native.Body)
		native.Body.Close()
		if err != nil {
			return fail(err)
		}
		if !matches(data, r.Options.Integrity) {
			return fail(errors.New("the response does not match Integrity"))
		}
		native.Body = io.NopCloser(bytes.NewReader(data))
	}
	res := &Response{native: native, method: method, redirected: redirected, ctx: ctx}
	// net/http never frees the connection of a response that was forgotten. Closing also reads
	// a small rest of the body in the background, so that the connection can be used again.
	runtime.AddCleanup(res, func(body io.Closer) { body.Close() }, io.Closer(native.Body))
	return res, nil
}

// matches reports whether data has one of the hashes of the strongest kind in a list. As in
// browsers, hashes of unknown kinds do not count.
func matches(data []byte, integrity string) bool {
	best, ok := 0, true
	for item := range strings.FieldsSeq(integrity) {
		kind, want, _ := strings.Cut(item, "-")
		want, _, _ = strings.Cut(want, "?")
		var sum []byte
		switch kind {
		case "sha256":
			s := sha256.Sum256(data)
			sum = s[:]
		case "sha384":
			s := sha512.Sum384(data)
			sum = s[:]
		case "sha512":
			s := sha512.Sum512(data)
			sum = s[:]
		default:
			continue
		}
		same := base64.StdEncoding.EncodeToString(sum) == want
		if len(sum) > best {
			best, ok = len(sum), same
		} else if len(sum) == best {
			ok = ok || same
		}
	}
	return ok
}

// Status returns the status, such as 200.
func (r *Response) Status() int { return r.native.StatusCode }

// StatusText returns the text after the status. It is empty with HTTP/2 and later.
func (r *Response) StatusText() string {
	if r.native.ProtoMajor > 1 {
		return "" // net/http makes one up
	}
	_, text, _ := strings.Cut(r.native.Status, " ")
	return text
}

// URL returns the URL of the response, after redirects.
func (r *Response) URL() string {
	u := *r.native.Request.URL
	u.Fragment, u.RawFragment = "", ""
	return u.String()
}

// Redirected reports whether the response is that of a redirect.
func (r *Response) Redirected() bool { return r.redirected }

// Type says how much of the response the page can see.
func (r *Response) Type() Type { return TypeBasic }

// Header returns the headers.
func (r *Response) Header() Headers { return Headers{r.native.Header} }

// Text reads the whole body as UTF-8.
func (r *Response) Text() (string, error) {
	data, err := r.Bytes()
	if err != nil {
		return "", err
	}
	text, err := unicode.UTF8BOM.NewDecoder().Bytes(data)
	return string(text), err
}

// Bytes reads the whole body.
func (r *Response) Bytes() ([]byte, error) {
	if r.closed || r.used || r.reading {
		return nil, errRead
	}
	r.used = true
	defer runtime.KeepAlive(r) // see Do
	data, err := io.ReadAll(r.native.Body)
	_ = r.native.Body.Close()
	if err != nil {
		return nil, r.failed(err)
	}
	return data, nil
}

// Read returns the next part of the body as soon as there is one, for responses that take
// long. done is set at the end, when there is no more data.
func (r *Response) Read() (data []byte, done bool, err error) {
	if r.closed || r.used {
		return nil, true, errRead
	}
	r.reading = true
	defer runtime.KeepAlive(r) // see Do
	if r.ended {
		return nil, true, nil
	}
	buf := make([]byte, 32<<10)
	for {
		n, err := r.native.Body.Read(buf)
		if n > 0 {
			return buf[:n], false, nil // an error comes again
		}
		if err != nil {
			_ = r.native.Body.Close()
			if err == io.EOF {
				r.ended = true
				return nil, true, nil
			}
			return nil, true, r.failed(err)
		}
	}
}

// failed returns the error of reading the body.
func (r *Response) failed(err error) error {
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
	_ = r.native.Body.Close()
}
