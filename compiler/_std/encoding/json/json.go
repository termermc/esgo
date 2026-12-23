// Package json is esgo's version of the standard library package. The compiler
// handles the functions itself, since it needs the types.
package json

func Unmarshal(data []byte, v any) error { return nil }

func Marshal(v any) ([]byte, error) { return nil, nil }
