// Package json is esgo's version of the standard library package. The compiler
// handles the functions itself, since it needs the types.
package json

type Options interface{ options() }

func Unmarshal(in []byte, out any, opts ...Options) error { return nil }

func Marshal(in any, opts ...Options) ([]byte, error) { return nil, nil }
