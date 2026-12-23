// Package json is esgo's version of the standard library package. The compiler
// handles Unmarshal itself, since it needs the target's type.
package json

func Unmarshal(data []byte, v any) error { return nil }
