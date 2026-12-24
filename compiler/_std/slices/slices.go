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

func EqualFunc[S1 ~[]E1, S2 ~[]E2, E1, E2 any](s1 S1, s2 S2, eq func(E1, E2) bool) bool {
	if len(s1) != len(s2) {
		return false
	}
	for i := range s1 {
		if !eq(s1[i], s2[i]) {
			return false
		}
	}
	return true
}

func Compare[S ~[]E, E cmp.Ordered](s1, s2 S) int {
	return CompareFunc(s1, s2, func(a, b E) int { return cmp.Compare(a, b) })
}

func CompareFunc[S1 ~[]E1, S2 ~[]E2, E1, E2 any](s1 S1, s2 S2, cmp func(E1, E2) int) int {
	for i := range s1 {
		if i >= len(s2) {
			return 1
		}
		if c := cmp(s1[i], s2[i]); c != 0 {
			return c
		}
	}
	if len(s1) < len(s2) {
		return -1
	}
	return 0
}

func IsSorted[S ~[]E, E cmp.Ordered](x S) bool {
	return IsSortedFunc(x, func(a, b E) int { return cmp.Compare(a, b) })
}

func IsSortedFunc[S ~[]E, E any](x S, cmp func(a, b E) int) bool {
	for i := 1; i < len(x); i++ {
		if cmp(x[i], x[i-1]) < 0 {
			return false
		}
	}
	return true
}

func BinarySearch[S ~[]E, E cmp.Ordered](x S, target E) (int, bool) {
	return BinarySearchFunc(x, target, func(a, b E) int { return cmp.Compare(a, b) })
}

func BinarySearchFunc[S ~[]E, E, T any](x S, target T, cmp func(E, T) int) (int, bool) {
	i, j := 0, len(x)
	for i < j {
		h := (i + j) / 2
		if cmp(x[h], target) < 0 {
			i = h + 1
		} else {
			j = h
		}
	}
	return i, i < len(x) && cmp(x[i], target) == 0
}

// Replace is toSpliced at most calls. See specialCall.
func Replace[S ~[]E, E any](s S, i, j int, v ...E) S {
	return append(append(s[:i], v...), s[j:]...)
}

func Repeat[S ~[]E, E any](x S, count int) S {
	if count < 0 {
		panic("cannot be negative")
	}
	var out S
	for range count {
		out = append(out, x...)
	}
	return out
}

// chunk is what loops use instead of Chunk. See nativeRange.
func chunk[S ~[]E, E any](s S, n int) []S {
	if n < 1 {
		panic("cannot be less than 1")
	}
	var out []S
	for i := 0; i < len(s); i += n {
		out = append(out, s[i:min(i+n, len(s))])
	}
	return out
}

func Chunk[S ~[]E, E any](s S, n int) iter.Seq[S] { return Values(chunk(s, n)) }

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

func CompactFunc[S ~[]E, E any](s S, eq func(E, E) bool) S {
	return meta.As[S](js.ValueOf(s).Call("filter", func(e E, i int) bool { return i == 0 || !eq(s[i-1], e) }))
}

// The largest is kept by its index, since structs cannot be stored here.
func MaxFunc[S ~[]E, E any](x S, cmp func(a, b E) int) E {
	if len(x) == 0 {
		panic("slices.MaxFunc: empty list")
	}
	m := 0
	for i := range x {
		if cmp(x[m], x[i]) < 0 {
			m = i
		}
	}
	return x[m]
}

func MinFunc[S ~[]E, E any](x S, cmp func(a, b E) int) E {
	if len(x) == 0 {
		panic("slices.MinFunc: empty list")
	}
	m := 0
	for i := range x {
		if cmp(x[i], x[m]) < 0 {
			m = i
		}
	}
	return x[m]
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

// SortedStableFunc is the same, because sorting is always stable in JavaScript.
//
//js:inline
func SortedStableFunc[E any](seq iter.Seq[E], cmp func(E, E) int) []E { return SortedFunc(seq, cmp) }

func AppendSeq[S ~[]E, E any](s S, seq iter.Seq[E]) S {
	var out S
	out = append(out, s...)
	for v := range seq {
		out = append(out, v)
	}
	return out
}
