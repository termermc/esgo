// Package slices is esgo's version of the standard library package.
package slices

import (
	"cmp"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

//js:inline
func Clone[S ~[]E, E any](s S) S { return meta.As[S](js.ValueOf(s).Call("slice")) }

//js:inline
func Delete[S ~[]E, E any](s S, i, j int) S {
	return meta.As[S](js.ValueOf(s).Call("toSpliced", i, j-i))
}

//js:inline
func Insert[S ~[]E, E any](s S, i int, v ...E) S { return append(append(s[:i], v...), s[i:]...) }

func Contains[S ~[]E, E comparable](s S, v E) bool { return Index(s, v) >= 0 }

func Index[S ~[]E, E comparable](s S, v E) int {
	for i := range s {
		if v == s[i] {
			return i
		}
	}
	return -1
}

func ContainsFunc[S ~[]E, E any](s S, f func(E) bool) bool { return IndexFunc(s, f) >= 0 }

func IndexFunc[S ~[]E, E any](s S, f func(E) bool) int {
	for i := range s {
		if f(s[i]) {
			return i
		}
	}
	return -1
}

//js:inline
func Reverse[S ~[]E, E any](s S) { js.ValueOf(s).Call("reverse") }

//js:inline
func Sort[S ~[]E, E cmp.Ordered](x S) {
	js.ValueOf(x).Call("sort", func(a, b E) int { return cmp.Compare(a, b) })
}

//js:inline
func SortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) { js.ValueOf(x).Call("sort", cmp) }

//js:inline
func SortStableFunc[S ~[]E, E any](x S, cmp func(a, b E) int) { js.ValueOf(x).Call("sort", cmp) }
