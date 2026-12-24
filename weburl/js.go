//go:build js

package weburl

import (
	"errors"
	"iter"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// URL is a URL that has a scheme. It is made by Parse, ParseRef, or Clone. A copy by
// assignment is still the same URL.
type URL js.Value

// Parse parses a URL that has a scheme.
func Parse(s string) (u URL, err error) {
	defer func() {
		if recover() != nil {
			err = invalid(s)
		}
	}()
	return URL(js.Global().Get("URL").New(s)), nil
}

// ParseRef parses a URL that can be relative to another one, as links on the page
// base are.
func ParseRef(base, ref string) (u URL, err error) {
	defer func() {
		if recover() != nil {
			if _, err = Parse(base); err == nil {
				err = invalid(ref)
			}
		}
	}()
	return URL(js.Global().Get("URL").New(ref, base)), nil
}

// Clone returns a copy of u.
//
//js:inline
//js:readonly
func (u URL) Clone() URL { return URL(js.Global().Get("URL").New(js.Value(u))) }

//js:inline
//js:readonly
func (u URL) String() string { return js.Value(u).Get("href").String() }

// Href returns the whole URL.
//
//js:inline
//js:readonly
func (u URL) Href() string { return js.Value(u).Get("href").String() }

// Origin returns the scheme, host, and port, or null if the URL's scheme has no origin.
//
//js:inline
//js:readonly
func (u URL) Origin() string { return js.Value(u).Get("origin").String() }

// Protocol returns the scheme with a colon, such as https:.
//
//js:inline
//js:readonly
func (u URL) Protocol() string { return js.Value(u).Get("protocol").String() }

//js:inline
//js:readonly
func (u URL) SetProtocol(s string) { js.Value(u).Set("protocol", s) }

//js:inline
//js:readonly
func (u URL) Username() string { return js.Value(u).Get("username").String() }

//js:inline
//js:readonly
func (u URL) SetUsername(s string) { js.Value(u).Set("username", s) }

//js:inline
//js:readonly
func (u URL) Password() string { return js.Value(u).Get("password").String() }

//js:inline
//js:readonly
func (u URL) SetPassword(s string) { js.Value(u).Set("password", s) }

// Host returns the host and the port, unless it is the scheme's default port.
//
//js:inline
//js:readonly
func (u URL) Host() string { return js.Value(u).Get("host").String() }

//js:inline
//js:readonly
func (u URL) SetHost(s string) { js.Value(u).Set("host", s) }

// Hostname returns the host without the port.
//
//js:inline
//js:readonly
func (u URL) Hostname() string { return js.Value(u).Get("hostname").String() }

//js:inline
//js:readonly
func (u URL) SetHostname(s string) { js.Value(u).Set("hostname", s) }

// Port returns the port. It is empty if it is the scheme's default port.
//
//js:inline
//js:readonly
func (u URL) Port() string { return js.Value(u).Get("port").String() }

//js:inline
//js:readonly
func (u URL) SetPort(s string) { js.Value(u).Set("port", s) }

// Pathname returns the encoded path.
//
//js:inline
//js:readonly
func (u URL) Pathname() string { return js.Value(u).Get("pathname").String() }

//js:inline
//js:readonly
func (u URL) SetPathname(s string) { js.Value(u).Set("pathname", s) }

// Search returns the encoded query with its question mark, or nothing if it is empty.
//
//js:inline
//js:readonly
func (u URL) Search() string { return js.Value(u).Get("search").String() }

//js:inline
//js:readonly
func (u URL) SetSearch(s string) { js.Value(u).Set("search", s) }

// Hash returns the encoded fragment with its number sign, or nothing if it is empty.
//
//js:inline
//js:readonly
func (u URL) Hash() string { return js.Value(u).Get("hash").String() }

//js:inline
//js:readonly
func (u URL) SetHash(s string) { js.Value(u).Set("hash", s) }

// SearchParams returns the decoded query. Changing it changes the URL, and the
// other way around.
//
//js:inline
//js:readonly
func (u URL) SearchParams() SearchParams {
	return SearchParams(js.Value(u).Get("searchParams"))
}

// SearchParams is a list of names and values, as in the query of a URL or in a
// form.
type SearchParams js.Value

// ParseSearch parses a query, with or without a question mark. It never fails.
//
//js:inline
func ParseSearch(query string) SearchParams {
	return SearchParams(js.Global().Get("URLSearchParams").New(query))
}

// Get returns the first value of a name, or an empty string if there is none.
func (p SearchParams) Get(name string) string {
	v := js.Value(p).Call("get", name)
	if v.IsNull() {
		return ""
	}
	return v.String()
}

// GetAll returns the values of a name.
//
//js:inline
//js:readonly
func (p SearchParams) GetAll(name string) []string {
	return meta.As[[]string](js.Value(p).Call("getAll", name))
}

// Has reports whether there is a value of a name.
//
//js:inline
//js:readonly
func (p SearchParams) Has(name string) bool { return js.Value(p).Call("has", name).Bool() }

// Len returns the number of values.
func (p SearchParams) Len() int { return js.Global().Get("Array").Call("from", js.Value(p)).Length() }

// Append adds a value to those of a name.
//
//js:inline
//js:readonly
func (p SearchParams) Append(name, value string) { js.Value(p).Call("append", name, value) }

// Set replaces the values of a name.
//
//js:inline
//js:readonly
func (p SearchParams) Set(name, value string) { js.Value(p).Call("set", name, value) }

// Delete removes the values of a name.
//
//js:inline
//js:readonly
func (p SearchParams) Delete(name string) { js.Value(p).Call("delete", name) }

// Sort sorts by name. Values of the same name keep their order.
//
//js:inline
//js:readonly
func (p SearchParams) Sort() { js.Value(p).Call("sort") }

// String returns the encoded query, without a question mark.
//
//js:inline
//js:readonly
func (p SearchParams) String() string { return js.Value(p).Call("toString").String() }

// All returns the names and values, in order.
func (p SearchParams) All() iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		entries := js.Value(p).Call("entries")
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

// EscapeComponent encodes text so that it can be a part of a path, or a name or
// value in a query.
//
//js:inline
func EscapeComponent(s string) string { return js.Global().Call("encodeURIComponent", s).String() }

// UnescapeComponent decodes text from EscapeComponent. It fails if a percent sign
// is not followed by two hexadecimal digits, or if the result is not valid UTF-8.
func UnescapeComponent(s string) (out string, err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("invalid escape in " + s)
		}
	}()
	return js.Global().Call("decodeURIComponent", s).String(), nil
}
