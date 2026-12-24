// Command subslices writes to slices that were cut from others, where that does
// not differ from Go. Package testdata/subslices has cases where it does.
package main

import "slices"

type box struct{ part []int }

type reader struct{ data []int }

type heap []int

func (h *heap) pop() int {
	old := *h
	last := len(old) - 1
	old[0], old[last] = old[last], old[0]
	x := old[last]
	*h = old[:last]
	return x
}

func half(s []int) []int { return s[:len(s)/2] }

func (b *box) trim() { b.part = half(b.part) }

func filled(n int) []int {
	out := make([]int, 10)
	for i := range out {
		out[i] = i
	}
	return out[:n]
}

func sum(s []int) int {
	n := 0
	for _, v := range s {
		n += v
	}
	return n
}

// closures passes subslices to closures that only read them.
func closures(s []int) {
	total := func(rows []int) int {
		n := len(rows)
		for i := range rows {
			n += rows[i]
		}
		return n + sum(rows)
	}
	var depth func(rows []int) int
	depth = func(rows []int) int {
		if len(rows) == 0 {
			return 0
		}
		return 1 + depth(rows[1:])
	}
	rows := s[:2]
	println(total(rows), total(s[1:]), depth(rows))
	func(rows []int) { println(len(rows)) }(rows)
}

func main() {
	closures([]int{1, 2, 3})
	s := []int{1, 2, 3, 4}

	parts := [][]int{slices.Clone(s[:2])}
	parts[0][0] = 9
	println(s[0], parts[0][0])

	// The list holds subslices, but only the list changes.
	list := [][]int{s[:2], s[2:]}
	list[1] = []int{5}
	println(list[1][0], s[2])

	q := []int{4, 5, 6}
	for len(q) > 1 {
		q = q[1:]
		q[0]++
	}
	println(q[0])

	b := &box{[]int{4, 5, 6, 7}}
	b.part = b.part[1:]
	b.part[0] = 8
	b.trim()
	b.part[0]++
	println(b.part[0], len(b.part))
	b.part = append(b.part[:0], 5)
	b.part[0]++
	println(b.part[0])

	h := heap{1, 2, 3}
	println(h.pop(), h.pop(), h[0])

	p := filled(3)
	p[0] = 7
	println(p[0], len(p))
	c := half(slices.Clone(s))
	c[0] = 7
	println(c[0], s[0])

	r := reader{s[1:]}
	println(r.data[0], half(s)[1])
}
