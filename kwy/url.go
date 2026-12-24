package kwy

import "strings"

// safe reports whether an attribute of an element cannot run a script by its URL.
func (a attr) safe(tag string) bool {
	switch strings.ToLower(a.name) {
	case "href", "src", "action", "formaction", "xlink:href":
		return !isScript(a.value)
	case "data":
		return !strings.EqualFold(tag, "object") || !isScript(a.value)
	}
	return true
}

// isScript reports whether a browser runs a URL as a script. Like browsers, it
// ignores control characters and spaces before the URL, and tabs and line breaks
// anywhere.
func isScript(url string) bool {
	const scheme = "javascript:"
	at := 0
	for i := 0; i < len(url); i++ {
		c := url[i]
		if c == '\t' || c == '\n' || c == '\r' || at == 0 && c <= ' ' {
			continue
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != scheme[at] {
			return false
		}
		at++
		if at == len(scheme) {
			return true
		}
	}
	return false
}
