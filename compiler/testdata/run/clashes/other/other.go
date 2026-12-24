// Package other has methods with the same names as those of package main.
package other

type T struct{ N int }

func (t *T) id() int { return t.N }

type ider interface{ id() int }

func New() any { return &T{1} }

func ID(v any) int {
	if v, ok := v.(ider); ok {
		return v.id()
	}
	return -1
}
