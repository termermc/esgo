/*
 * Copyright 2019 National Library of Norway.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *       http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// Changed from the original: see README.md.

package whatwg

import (
	"strconv"
	"strings"
)

// URL represents a URL.
type URL struct {
	scheme   string
	username string
	password string
	host     string
	query    string
	fragment string

	path         *path
	searchParams *SearchParams

	port        uint16
	defaultPort uint16

	hasHost     bool
	hasQuery    bool
	hasFragment bool
	isSpecial   bool
	hasPort     bool
}

// Href implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Href() string {
	var out strings.Builder

	// Let output be url’s scheme
	out.WriteString(u.scheme)
	// and U+003A (:) concatenated.
	out.WriteByte(':')
	// If url’s host is non-null:
	if u.hasHost {
		out.WriteString("//")
		// If url includes credentials, then:
		if u.username != "" || u.password != "" {
			// Append url’s username to output.
			if u.username != "" {
				out.WriteString(u.username)
			}
			// If url’s password is not the empty string,
			if u.password != "" {
				// then append U+003A (:),
				out.WriteByte(':')
				// followed by url’s password, to output.
				out.WriteString(u.password)
			}
			// Append U+0040 (@) to output.
			out.WriteByte('@')
		}
		// Append url’s host, serialized, to output.
		out.WriteString(u.host)
		// If url’s port is non-null,
		if u.hasPort {
			// append U+003A (:)
			out.WriteByte(':')
			// followed by url’s port, serialized, to output.
			out.WriteString(u.Port())
		}
	}
	// If url’s host is null, url does not have an opaque path, url’s path’s size is greater than 1, and url’s path[0] is the empty string,
	if !u.hasHost && u.path.needsDisambiguation() {
		// then append U+002F (/) followed by U+002E (.) to output.
		out.WriteString("/.")
		// Note: This prevents web+demo:/.//not-a-host/ or web+demo:/path/..//not-a-host/,
		// when parsed and then serialized, from ending up as web+demo://not-a-host/
		// (they end up as web+demo:/.//not-a-host/).
	}

	// Append the result of URL path serializing url to output.
	out.WriteString(u.path.String())

	// If url’s query is non-null,

	if u.hasQuery {
		// append U+003F (?),
		out.WriteByte('?')
		// followed by url’s query, to output.
		out.WriteString(u.query)
	}
	// If url’s fragment is non-null,
	if u.hasFragment {
		// then append U+0023 (#),
		out.WriteByte('#')
		// followed by url’s fragment, to output.
		out.WriteString(u.fragment)
	}
	// Return output.
	return out.String()
}

// Protocol implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Protocol() string {
	// return this’s URL’s scheme, followed by U+003A (:).
	return u.scheme + ":"
}

// SetProtocol implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetProtocol(scheme string) {
	// basic URL parse the given value,
	if !strings.HasSuffix(scheme, ":") {
		// followed by U+003A (:),
		scheme = scheme + ":"
	}
	// with this’s URL as url and scheme start state as state override.
	_, _ = basicParse(scheme, nil, u, StateSchemeStart)
}

// Username implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Username() string {
	// return this’s URL’s username.
	return u.username
}

// SetUsername implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetUsername(username string) {
	// If this’s URL cannot have a username/password/port, then return.
	if !u.hasHost || u.host == "" || u.scheme == "file" {
		return
	}
	if username == "" {
		u.username = ""
		return
	}
	// Set the username given this’s URL and the given value.
	u.username = PercentEncode(username, UserInfoPercentEncodeSet)
}

// Password implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Password() string {
	// return this’s URL’s password.
	return u.password
}

// SetPassword implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetPassword(password string) {
	// If this’s URL cannot have a username/password/port,
	if !u.hasHost || u.host == "" || u.scheme == "file" {
		// then return.
		return
	}
	if password == "" {
		u.password = ""
		return
	}
	// Set the password given this’s URL and the given value.
	u.password = PercentEncode(password, UserInfoPercentEncodeSet)
}

// Host implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Host() string {
	// If url’s host is null,
	if !u.hasHost {
		// then return the empty string.
		return ""
	}
	// If url’s port is null,
	if !u.hasPort {
		// return url’s host, serialized.
		return u.host
	}
	// Return url’s host, serialized, followed by U+003A (:) and url’s port, serialized.
	return u.host + ":" + u.Port()
}

// SetHost implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetHost(host string) {
	// If this’s URL has an opaque path,
	if u.path.isOpaque() {
		// then return.
		return
	}
	// Basic URL parse the given value with this’s URL as url and host state as state override.
	_, _ = basicParse(host, nil, u, StateHost)
}

// Hostname implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Hostname() string {
	// If this’s URL’s host is null,
	if !u.hasHost {
		// then return the empty string.
		return ""
	}
	// Return this’s URL’s host, serialized.
	return u.host
}

// SetHostname implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetHostname(host string) {
	// If this’s URL has an opaque path,
	if u.path.isOpaque() {
		// then return.
		return
	}
	// Basic URL parse the given value with this’s URL as url and hostname state as state override.
	_, _ = basicParse(host, nil, u, StateHostname)
}

// Port implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Port() string {
	// If this’s URL’s port is null,
	if !u.hasPort {
		// then return the empty string.
		return ""
	}
	// Return this’s URL’s port, serialized.
	return strconv.Itoa(int(u.port))
}

// SetPort implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetPort(port string) {
	// If this’s URL cannot have a username/password/port, then return.
	if !u.hasHost || u.host == "" || u.scheme == "file" {
		return
	}
	// If the given value is the empty string,
	if port == "" {
		// then set this’s URL’s port to null.
		u.hasPort = false
		u.port = 0
		return
	}
	// Otherwise, basic URL parse the given value with this’s URL as url
	// and port state as state override.
	_, _ = basicParse(port, nil, u, StatePort)
}

// Pathname implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Pathname() string {
	// return the result of URL path serializing this’s URL.
	return u.path.String()
}

// SetPathname implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetPathname(path string) {
	// If this’s URL has an opaque path,
	if u.path.isOpaque() {
		// then return
		return
	}
	// Empty this’s URL’s path.
	u.path.init()
	// Basic URL parse the given value with this’s URL as url
	// and path start state as state override.
	_, _ = basicParse(path, nil, u, StatePathStart)
}

// Search implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Search() string {
	// If this’s URL’s query is either null or the empty string,
	if !u.hasQuery || len(u.query) == 0 {
		// then return the empty string.
		return ""
	}
	// Return U+003F (?), followed by this’s URL’s query.
	return "?" + u.query
}

// SetSearch implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetSearch(query string) {
	// Let url be this’s URL.

	// If the given value is the empty string,
	if query == "" {
		// then set url’s query to null,
		u.query = ""
		u.hasQuery = false
		if !u.hasFragment {
			u.path.stripTrailingSpacesIfOpaque()
		}
		u.refreshSearchParams()
		// and return.
		return
	}
	// Let input be the given value with a single leading U+003F (?) removed, if any.
	if query[0] == '?' {
		query = query[1:]
	}
	// Set url’s query to the empty string.
	u.query = ""
	u.hasQuery = false
	// Basic URL parse input with url as url and query state as state override.
	_, _ = basicParse(query, nil, u, StateQuery)
	if query == "" && !u.hasFragment {
		u.path.stripTrailingSpacesIfOpaque()
	}
	u.refreshSearchParams()
}

func (u *URL) refreshSearchParams() {
	if u.searchParams == nil {
		return
	}
	u.searchParams.values.Init(u.query)
}

// SearchParams implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SearchParams() *SearchParams {
	// return this’s query object.
	if u.searchParams == nil {
		var v params
		if u.hasQuery {
			v.Init(u.query)
		}
		u.searchParams = &SearchParams{url: u, values: v}
	}
	return u.searchParams
}

// Hash implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Hash() string {
	// If this’s URL’s fragment is either null or the empty string,
	if !u.hasFragment || len(u.fragment) == 0 {
		// then return the empty string.
		return ""
	}
	// Return U+0023 (#), followed by this’s URL’s fragment.
	return "#" + u.fragment
}

// SetHash implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) SetHash(fragment string) {
	// If the given value is the empty string,
	if fragment == "" {
		// then set this’s URL’s fragment to null
		u.fragment = ""
		u.hasFragment = false

		// Out-of-spec: Strip potential trailing path spaces if the URL is opaque
		if !u.hasQuery {
			u.path.stripTrailingSpacesIfOpaque()
		}
		// and return.
		return
	}
	// Let input be the given value with a single leading U+0023 (#) removed, if any.
	if fragment[0] == '#' {
		fragment = fragment[1:]
	}
	// Set this’s URL’s fragment to the empty string.
	u.fragment = ""
	u.hasFragment = true
	// Basic URL parse input with this’s URL as url and fragment state as state override.
	_, _ = basicParse(fragment, nil, u, StateFragment)
}

// Clone returns a deep copy of the URL.
func (u *URL) Clone() *URL {
	c := *u
	c.path = u.path.clone()
	c.searchParams = nil
	return &c
}

// Origin implements WHATWG url api (https://url.spec.whatwg.org/#api)
func (u *URL) Origin() string {
	switch {
	case u.scheme == "blob":
		// If url’s blob URL entry is non-null, then return its origin: there are
		// no entries here. Let pathURL be the result of parsing the result of URL
		// path serializing url. Return its origin if its scheme is http, https or
		// file, and an opaque origin otherwise.
		if p, err := Parse(u.Pathname(), nil); err == nil && (p.scheme == "http" || p.scheme == "https") {
			return p.Origin()
		}
	case u.isSpecial && u.scheme != "file":
		// Return the tuple origin (url’s scheme, url’s host, url’s port, null).
		return u.scheme + "://" + u.Host()
	}
	// Return a new opaque origin.
	return "null"
}

func classifyDefaultSpecial(scheme string) (port uint16, isSpecial bool) {
	switch scheme {
	case "ftp":
		return 21, true
	case "http", "ws":
		return 80, true
	case "https", "wss":
		return 443, true
	case "file":
		return 0, true
	default:
		return 0, false
	}
}

func (u *URL) normalizePort() {
	if !u.isSpecial || !u.hasPort {
		return
	}
	if u.port == u.defaultPort {
		u.hasPort = false
		u.port = 0
	}
}
