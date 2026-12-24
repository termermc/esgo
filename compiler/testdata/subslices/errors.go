// Command subslices has writes that would change another slice in Go.
package main

import (
	"slices"
)

type box struct{ part []int }

type holder struct{ list [][]int }

func half(s []int) []int { return s[:len(s)/2] }

func two(s []int) (int, []int) { return 0, half(s) }

func same[T any](s []T) []T { return s }

func (b box) head() []int { return b.part[:1] }

func set(s []int) { s[0] = 1 }

func setAlias(s []int) {
	t := s
	t[0] = 1
}

func fields(s []int, cut []int) {
	b := box{s[1:]}
	b.part[0] = 1   // want "write through subslice b.part (from errors.go:28); use slices.Clone"
	set(b.part)     // want "set writes to subslice b.part (from errors.go:28); use slices.Clone"
	b.head()[0] = 1 // want "write through subslice; use slices.Clone"

	var h holder
	h.list = append(h.list, s[1:])
	h.list[0][0] = 1 // want "write through subslice h.list[0] (from errors.go:34); use slices.Clone"
	h.list[0] = cut
	for _, x := range h.list {
		clear(x) // want "clear writes to subslice x; use slices.Clone"
	}
}

func containers(s []int) {
	m := map[string][]int{}
	m["a"] = s[1:]
	m["a"][0] = 1 // want "write through subslice m["a"] (from errors.go:44); use slices.Clone"

	c := make(chan []int, 1)
	c <- s[1:]
	x := <-c
	x[0] = 1 // want "write through subslice x; use slices.Clone"

	chunks := slices.Collect(slices.Chunk(s, 2))
	slices.Reverse(chunks[0]) // want "slices.Reverse writes to subslice chunks[0] (from errors.go:52); use slices.Clone"
}

func results(s []int) {
	a := half(s)
	a[0] = 1 // want "write through subslice a; use slices.Clone"
	_, b := two(s)
	b[0] = 1 // want "write through subslice b; use slices.Clone"
	c := same(s[1:])
	c[0] = 1 // want "write through subslice c; use slices.Clone"
	d := slices.Clip(s[1:])
	d[0] = 1 // want "write through subslice d; use slices.Clone"
	f := func() []int { return s[1:] }
	f()[0] = 1      // want "write through subslice; use slices.Clone"
	setAlias(s[1:]) // want "setAlias writes to subslice; use slices.Clone"
	same(s)[0] = 1
}

func reslices(s []int) {
	q := s
	q = q[1:]
	q[0] = 1 // want "write through subslice q; use slices.Clone"

	own := []int{1, 2}
	old := own
	own = own[1:]
	own[0] = 1 // want "write through subslice own; use slices.Clone"
	println(old[1])
}

func closures(s []int, b *box) {
	write := func(p []int) { p[0] = 1 }
	write(s[1:]) // want "this call writes to subslice; use slices.Clone"
	indirect := func(p []int) { set(p) }
	indirect(s[1:]) // want "this call writes to subslice; use slices.Clone"
	keep := func(p []int) { b.part = p }
	keep(s[1:]) // want "cannot tell whether this call writes to subslice; use slices.Clone"
	alias := func(p []int) {
		q := p
		q[0] = 1
	}
	alias(s[1:]) // want "cannot tell whether this call writes to subslice; use slices.Clone"
	back := func(p []int) []int { return p }
	back(s[1:])[0] = 1 // want "cannot tell whether this call writes to subslice; use slices.Clone"
	both := func(p []int) {}
	if len(s) > 2 {
		both = write
	}
	both(s[1:]) // want "cannot tell whether this call writes to subslice; use slices.Clone"
}

func main() {
	closures(nil, nil)
	s := []int{1, 2, 3, 4}
	fields(s, s)
	containers(s)
	results(s)
	reslices(s)
	println(s[0])
}
