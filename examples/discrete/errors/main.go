package main

import "errors"

var ErrOffline = errors.New("offline")

// Implements error, so it can be type-checked without //js:typed.
type NotFoundError struct{ Path string }

func (e *NotFoundError) Error() string { return "not found: " + e.Path }

func load(path string) (string, error) {
	switch path {
	case "/":
		return "home", nil
	case "/slow":
		return "", ErrOffline
	}
	return "", &NotFoundError{Path: path}
}

func main() {
	for _, path := range []string{"/", "/slow", "/nope"} {
		page, err := load(path)
		if err == nil {
			println("ok", page)
		} else if errors.Is(err, ErrOffline) {
			println("retry", err.Error())
		} else if nf, ok := errors.AsType[*NotFoundError](err); ok {
			println("missing", nf.Path, "-", err.Error())
		}
	}
}
