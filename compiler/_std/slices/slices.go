// Package slices is esgo's version of the standard library package.
package slices

import (
	"cmp"
	"iter"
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

//js:inline
func Grow[S ~[]E, E any](s S, n int) S { return s }

//js:inline
func Clip[S ~[]E, E any](s S) S { return s }

func Equal[S ~[]E, E comparable](s1, s2 S) bool {
	if len(s1) != len(s2) {
		return false
	}
	for i := range s1 {
		if s1[i] != s2[i] {
			return false
		}
	}
	return true
}

func Concat[S ~[]E, E any](slices ...S) S {
	var out S
	for _, s := range slices {
		out = append(out, s...)
	}
	return out
}

func Compact[S ~[]E, E comparable](s S) S {
	var out S
	for i := range s {
		if i == 0 || s[i] != s[i-1] {
			out = append(out, s[i])
		}
	}
	return out
}

//js:inline
func DeleteFunc[S ~[]E, E any](s S, del func(E) bool) S {
	return meta.As[S](js.ValueOf(s).Call("filter", func(e E) bool { return !del(e) }))
}

func Max[S ~[]E, E cmp.Ordered](x S) E {
	if len(x) == 0 {
		panic("slices.Max: empty list")
	}
	m := x[0]
	for i := range x {
		if x[i] > m || x[i] != x[i] { // NaN
			m = x[i]
		}
	}
	return m
}

func Min[S ~[]E, E cmp.Ordered](x S) E {
	if len(x) == 0 {
		panic("slices.Min: empty list")
	}
	m := x[0]
	for i := range x {
		if x[i] < m || x[i] != x[i] { // NaN
			m = x[i]
		}
	}
	return m
}

func All[S ~[]E, E any](s S) iter.Seq2[int, E] {
	return func(yield func(int, E) bool) {
		for i := range s {
			if !yield(i, s[i]) {
				return
			}
		}
	}
}

func Values[S ~[]E, E any](s S) iter.Seq[E] {
	return func(yield func(E) bool) {
		for i := range s {
			if !yield(s[i]) {
				return
			}
		}
	}
}

func Backward[S ~[]E, E any](s S) iter.Seq2[int, E] {
	return func(yield func(int, E) bool) {
		for i := len(s) - 1; i >= 0; i-- {
			if !yield(i, s[i]) {
				return
			}
		}
	}
}

func Collect[E any](seq iter.Seq[E]) []E {
	var out []E
	for v := range seq {
		out = append(out, v)
	}
	return out
}

func Sorted[E cmp.Ordered](seq iter.Seq[E]) []E {
	out := Collect(seq)
	Sort(out)
	return out
}

func SortedFunc[E any](seq iter.Seq[E], cmp func(E, E) int) []E {
	out := Collect(seq)
	SortFunc(out, cmp)
	return out
}
