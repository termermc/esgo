//go:build js

package meta

import "syscall/js"

// Value is a JavaScript value.
type Value = js.Value

// Import returns a JavaScript module. It can only be the value of a package
// variable, and path must be a constant:
//
//	var confetti = meta.Import("/vendor/confetti.js")
//
// becomes:
//
//	import * as confetti from "/vendor/confetti.js"
//
// The module's exports are properties of the value, and its default export is
// called default. A path that starts with a dot is relative to the compiled
// module. If the variable is _, the module is only loaded for its side effects.
func Import(path string) Value {
	panic("meta.Import only works in esgo")
}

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

// OmitZero returns v, or undefined if v is a zero value. It is for optional
// properties of a literal in Object, which are left out if v is known to be zero:
//
//	meta.Object(map[string]any{"mode": meta.OmitZero(mode)})
//
// becomes one of:
//
//	{ mode: mode || undefined }
//	{ mode: "cors" }
//	{}
//
// v must be a string, a boolean, an integer, a JavaScript value, or a map with string
// keys. The zero JavaScript value is undefined, so null is kept. A map becomes an object,
// as with Object, but a nil one is left out. Its values cannot be maps or interfaces.
//
// If a //js:inline function does this with the fields of a struct, only calls that
// create the struct with a literal are inlined. The others would repeat every property.
func OmitZero[T any](v T) js.Value {
	panic("meta.OmitZero only works in esgo")
}

// JSMap returns the JavaScript Map that esgo uses for m. It is not a copy, and it
// is null if m is nil.
func JSMap[M ~map[K]V, K comparable, V any](m M) js.Value {
	panic("meta.JSMap only works in esgo")
}
