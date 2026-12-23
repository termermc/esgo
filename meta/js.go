//go:build js

package meta

import "syscall/js"

// As converts a JavaScript value to a Go type without checking it. The value
// must already have the form that esgo uses for T.
func As[T any](v js.Value) T {
	panic("meta.As only works in esgo")
}
