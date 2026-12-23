//go:build js

package meta

import "syscall/js"

// As converts a JavaScript value to a Go type without checking it. The value
// must already have the form that esgo uses for T.
func As[T any](v js.Value) T {
	panic("meta.As only works in esgo")
}

// Object returns a new JavaScript object with the entries of m. Values are not
// converted, so a map inside m needs its own call. In JavaScript, a literal
// becomes an object literal: { name: value }.
func Object[M ~map[K]V, K ~string, V any](m M) js.Value {
	panic("meta.Object only works in esgo")
}

// JSMap returns the JavaScript Map that esgo uses for m. It is not a copy, and it
// is null if m is nil.
func JSMap[M ~map[K]V, K comparable, V any](m M) js.Value {
	panic("meta.JSMap only works in esgo")
}
