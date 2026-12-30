// Package fetch sends HTTP requests with the API of browsers, but typed. It also works in
// native Go, for shared code, where it uses net/http.
//
//	res, err := fetch.Get(ctx, "https://example.com/users/1")
//	if err != nil {
//		return err
//	}
//	user, err := res.JSON[User]()
//
// A response that is not needed to its end should be closed, which stops it and frees its
// connection. Otherwise that happens at some point after nothing refers to it anymore.
//
// Natively, only Header, Redirect, and Integrity of the Options do something, since the
// others are about pages: there are no cookies, no cache, and no other origins. URLs must have
// a scheme there.
package fetch

import (
	"context"
	"encoding/json"
	"strconv"
)

// Request is a request to a server.
type Request struct {
	// The HTTP method to use.
	// Defaults to GET if empty.
	Method string

	// URL can be relative to the page.
	URL string

	// Body is what to send. GET and HEAD cannot have one.
	Body Body

	Options Options
}

// Options says how to send a request, but not what. It can be used for several. The zero
// value has the defaults of browsers.
type Options struct {
	// Header has the headers to send. Names are not case-sensitive. The Content-Type is that of the body unless it is
	// set here. Browsers do not send some headers, such as Cookie.
	Header map[string]string

	// Credentials says when to send and store cookies. The default is
	// CredentialsSameOrigin.
	Credentials Credentials

	// Mode says what may be requested from other origins. The default is ModeCORS.
	Mode Mode

	// Cache says how to use the browser's HTTP cache.
	Cache Cache

	// Redirect says what to do with redirects. The default is RedirectFollow.
	Redirect Redirect

	// Referrer is the URL that the server sees as the Referer, if the policy lets it. It must have the origin of the
	// page. The default is the page.
	Referrer string

	// ReferrerPolicy says which part of the referrer to send. The default is that of the page.
	ReferrerPolicy ReferrerPolicy

	// Integrity has hashes that the body of the response must have, such as sha256-..., in the form of the integrity
	// attribute in HTML. The request fails if it does not.
	Integrity string

	// KeepAlive lets the request finish after the page was closed. Browsers limit the bodies of all such requests to
	// 64KiB.
	KeepAlive bool

	// Priority is how important the request is compared to others of the same kind.
	Priority Priority
}

// Credentials says when to send and store cookies.
type Credentials string

const (
	CredentialsOmit       Credentials = "omit"
	CredentialsSameOrigin Credentials = "same-origin"

	// CredentialsInclude is also for other origins, which must allow it.
	CredentialsInclude Credentials = "include"
)

// Mode says what may be requested from other origins.
type Mode string

const (
	// ModeCORS allows other origins that allow the page's.
	ModeCORS Mode = "cors"

	// ModeNoCORS allows other origins, but the response is opaque. See TypeOpaque.
	ModeNoCORS Mode = "no-cors"

	// ModeSameOrigin fails for other origins.
	ModeSameOrigin Mode = "same-origin"
)

// Cache says how to use the browser's HTTP cache.
type Cache string

const (
	// CacheDefault uses fresh responses, and asks the server about others.
	CacheDefault Cache = "default"

	// CacheNoStore neither uses nor changes the cache.
	CacheNoStore Cache = "no-store"

	// CacheReload does not use the cache, but stores the response.
	CacheReload Cache = "reload"

	// CacheNoCache asks the server whether a cached response is still right.
	CacheNoCache Cache = "no-cache"

	// CacheForce uses cached responses even if they are not fresh.
	CacheForce Cache = "force-cache"

	// CacheOnly fails if there is no cached response. It needs ModeSameOrigin.
	CacheOnly Cache = "only-if-cached"
)

// Redirect says what to do with redirects.
type Redirect string

const (
	// RedirectFollow follows up to 20 of them.
	RedirectFollow Redirect = "follow"

	// RedirectError makes the request fail.
	RedirectError Redirect = "error"

	// RedirectManual returns the redirect. Browsers hide everything about it: its type is
	// TypeOpaqueRedirect, and its status is 0. Natively it is a normal response.
	RedirectManual Redirect = "manual"
)

// ReferrerPolicy says which part of the referrer to send.
type ReferrerPolicy string

const (
	ReferrerNone                        ReferrerPolicy = "no-referrer"
	ReferrerNoneWhenDowngrade           ReferrerPolicy = "no-referrer-when-downgrade"
	ReferrerSameOrigin                  ReferrerPolicy = "same-origin"
	ReferrerOrigin                      ReferrerPolicy = "origin"
	ReferrerStrictOrigin                ReferrerPolicy = "strict-origin"
	ReferrerOriginWhenCrossOrigin       ReferrerPolicy = "origin-when-cross-origin"
	ReferrerStrictOriginWhenCrossOrigin ReferrerPolicy = "strict-origin-when-cross-origin"
	ReferrerUnsafeURL                   ReferrerPolicy = "unsafe-url"
)

// Priority is how important a request is.
type Priority string

const (
	PriorityHigh Priority = "high"
	PriorityLow  Priority = "low"
	PriorityAuto Priority = "auto"
)

// Type says how much of a response the page can see.
type Type string

const (
	// TypeBasic is a response from the page's origin. Natively, all are.
	TypeBasic Type = "basic"

	// TypeCORS is from another origin. Only headers that it allows are there.
	TypeCORS Type = "cors"

	// TypeOpaque is from another origin with ModeNoCORS. Its status is 0, and it has no headers
	// and no body.
	TypeOpaque Type = "opaque"

	// TypeOpaqueRedirect is for RedirectManual.
	TypeOpaqueRedirect Type = "opaqueredirect"

	// TypeDefault is a response that a script made, such as a service worker.
	TypeDefault Type = "default"
)

// Error is the error of a request without a response, or whose response stopped before its
// end. If a context stopped it, the error is that of the context instead.
type Error struct {
	Method, URL string

	// Reason is for developers. Browsers do not say what the problem was, and call it
	// something like "Failed to fetch".
	Reason string
}

func (e *Error) Error() string { return e.Method + " " + e.URL + ": " + e.Reason }

// StatusError is the error of a response whose status is not from 200 to 299. Only
// Response.Check returns it.
type StatusError struct {
	Method string
	URL    string
	Status int
}

func (e *StatusError) Error() string {
	return e.Method + " " + e.URL + ": status " + strconv.Itoa(e.Status)
}

// Get sends a GET request with the default options.
func Get(ctx context.Context, url string) (*Response, error) {
	return Do(ctx, &Request{URL: url})
}

// Post sends a POST request with the default options.
func Post(ctx context.Context, url string, body Body) (*Response, error) {
	return Do(ctx, &Request{Method: "POST", URL: url, Body: body})
}

// JSON returns a body with a value as JSON.
func JSON[T any](v T) (Body, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return Body{}, err
	}
	return typed(string(data), "application/json"), nil
}

// OK reports whether the status is from 200 to 299.
func (r *Response) OK() bool { return r.Status() >= 200 && r.Status() <= 299 }

// Check returns a *StatusError unless the response is OK. It closes the response then.
func (r *Response) Check() error {
	if r.OK() {
		return nil
	}
	r.Close()
	return &StatusError{r.method, r.URL(), r.Status()}
}

// JSON reads the whole body, and decodes it. T must be a struct type with a name.
func (r *Response) JSON[T any]() (T, error) {
	var v T
	text, err := r.Text()
	if err == nil {
		err = json.Unmarshal([]byte(text), &v)
	}
	return v, err
}
