//go:build !js

package weburl

import (
	"errors"
	"iter"
	"strings"
	"unicode/utf8"

	"pkg.termer.net/esgo/weburl/internal/whatwg"
)

// URL is a URL that has a scheme. It is made by Parse, ParseRef, or Clone. A copy by
// assignment is still the same URL.
type URL struct{ u *whatwg.URL }

// Parse parses a URL that has a scheme.
func Parse(s string) (URL, error) {
	u, err := whatwg.Parse(s, nil)
	if err != nil {
		return URL{}, invalid(s)
	}
	return URL{u}, nil
}

// ParseRef parses a URL that can be relative to another one, as links on the page
// base are.
func ParseRef(base, ref string) (URL, error) {
	b, err := whatwg.Parse(base, nil)
	if err != nil {
		return URL{}, invalid(base)
	}
	u, err := whatwg.Parse(ref, b)
	if err != nil {
		return URL{}, invalid(ref)
	}
	return URL{u}, nil
}

// Clone returns a copy of u.
func (u URL) Clone() URL { return URL{u.u.Clone()} }

func (u URL) String() string { return u.u.Href() }

// Href returns the whole URL.
func (u URL) Href() string { return u.u.Href() }

// Origin returns the scheme, host, and port, or null if the URL's scheme has no origin.
func (u URL) Origin() string { return u.u.Origin() }

// Protocol returns the scheme with a colon, such as https:.
func (u URL) Protocol() string { return u.u.Protocol() }

func (u URL) SetProtocol(s string) { u.u.SetProtocol(s) }

func (u URL) Username() string { return u.u.Username() }

func (u URL) SetUsername(s string) { u.u.SetUsername(s) }

func (u URL) Password() string { return u.u.Password() }

func (u URL) SetPassword(s string) { u.u.SetPassword(s) }

// Host returns the host and the port, unless it is the scheme's default port.
func (u URL) Host() string { return u.u.Host() }

func (u URL) SetHost(s string) { u.u.SetHost(s) }

// Hostname returns the host without the port.
func (u URL) Hostname() string { return u.u.Hostname() }

func (u URL) SetHostname(s string) { u.u.SetHostname(s) }

// Port returns the port. It is empty if it is the scheme's default port.
func (u URL) Port() string { return u.u.Port() }

func (u URL) SetPort(s string) { u.u.SetPort(s) }

// Pathname returns the encoded path.
func (u URL) Pathname() string { return u.u.Pathname() }

func (u URL) SetPathname(s string) { u.u.SetPathname(s) }

// Search returns the encoded query with its question mark, or nothing if it is empty.
func (u URL) Search() string { return u.u.Search() }

func (u URL) SetSearch(s string) { u.u.SetSearch(s) }

// Hash returns the encoded fragment with its number sign, or nothing if it is empty.
func (u URL) Hash() string { return u.u.Hash() }

func (u URL) SetHash(s string) { u.u.SetHash(s) }

// SearchParams returns the decoded query. Changing it changes the URL, and the
// other way around.
func (u URL) SearchParams() SearchParams { return SearchParams{u.u.SearchParams()} }

// SearchParams is a list of names and values, as in the query of a URL or in a
// form.
type SearchParams struct{ p *whatwg.SearchParams }

// ParseSearch parses a query, with or without a question mark. It never fails.
func ParseSearch(query string) SearchParams {
	return SearchParams{whatwg.NewSearchParams(query)}
}

// Get returns the first value of a name, or an empty string if there is none.
func (p SearchParams) Get(name string) string { return p.p.Get(name) }

// GetAll returns the values of a name.
func (p SearchParams) GetAll(name string) []string { return p.p.GetAll(name) }

// Has reports whether there is a value of a name.
func (p SearchParams) Has(name string) bool { return p.p.Has(name) }

// Len returns the number of values.
func (p SearchParams) Len() int { return p.p.Len() }

// Append adds a value to those of a name.
func (p SearchParams) Append(name, value string) { p.p.Append(name, value) }

// Set replaces the values of a name.
func (p SearchParams) Set(name, value string) { p.p.Set(name, value) }

// Delete removes the values of a name.
func (p SearchParams) Delete(name string) { p.p.Delete(name) }

// Sort sorts by name. Values of the same name keep their order.
func (p SearchParams) Sort() { p.p.Sort() }

// String returns the encoded query, without a question mark.
func (p SearchParams) String() string { return p.p.String() }

// All returns the names and values, in order.
func (p SearchParams) All() iter.Seq2[string, string] { return p.p.All() }

// EscapeComponent encodes text so that it can be a part of a path, or a name or
// value in a query.
func EscapeComponent(s string) string {
	return whatwg.PercentEncode(strings.ToValidUTF8(s, "\uFFFD"), whatwg.ComponentPercentEncodeSet)
}

// UnescapeComponent decodes text from EscapeComponent. It fails if a percent sign
// is not followed by two hexadecimal digits, or if the result is not valid UTF-8.
func UnescapeComponent(s string) (string, error) {
	out, ok := whatwg.PercentDecode(s)
	if !ok || !utf8.ValidString(out) {
		return "", errors.New("invalid escape in " + s)
	}
	return out, nil
}
