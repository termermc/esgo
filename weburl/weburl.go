// Package weburl has the URL and URLSearchParams of browsers, for code that runs
// both on a server and in a browser. In JavaScript, it is only the browser's own
// version. Natively, it follows the same standard, https://url.spec.whatwg.org.
//
// This is not net/url, which treats many URLs differently than browsers do. The
// names are those of JavaScript, and so are the results: components are encoded,
// and Search and Hash start with their delimiter if they are not empty.
//
// Setters ignore values that are not valid, except that they encode characters
// that need it.
package weburl

import "errors"

func invalid(s string) error { return errors.New("invalid URL: " + s) }
