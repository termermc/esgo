package main

import (
	"iter"
	"maps"
	"slices"
)

func count(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := range n {
			if !yield(i) {
				println("stopped at", i)
				return
			}
		}
	}
}

type tree struct {
	left, right *tree
	v           int
}

func (t *tree) all(yield func(int) bool) bool {
	return t == nil || t.left.all(yield) && yield(t.v) && t.right.all(yield)
}

func (t *tree) All() iter.Seq[int] { return func(yield func(int) bool) { t.all(yield) } }

func (t *tree) Walk(yield func(depth, v int) bool) {
	if t != nil && yield(0, t.v) {
		t.left.Walk(func(d, v int) bool { return yield(d+1, v) })
	}
}

type point struct{ X, Y int }

func points(yield func(int, point) bool) {
	p := point{1, 2}
	for i := range 3 {
		if !yield(i, p) {
			return
		}
		p.X++
	}
}

func find(want int) (int, string) {
	for v := range count(10) {
		if v == want {
			return v, "found"
		}
	}
	return -1, "missing"
}

func nested() (out []int) {
	defer func() { out = append(out, 99) }()
outer:
	for a := range count(5) {
	inner:
		for b := range count(5) {
			switch {
			case b == 1:
				continue
			case b == 3:
				break inner
			case a == 1:
				continue outer
			case a == 3:
				break outer
			}
			for i := range 3 {
				if i == 1 {
					continue inner
				}
				out = append(out, a*10+b)
			}
		}
		out = append(out, a)
	}
	for a := range count(3) {
		for range count(2) {
			if a == 1 {
				return append(out, 7)
			}
		}
	}
	return nil
}

func deferred() (s string) {
	for i := range count(3) {
		defer func() { s += string(rune('a' + i)) }()
	}
	s = "x"
	return s
}

func fib(yield func(int) bool) {
	a, b := 0, 1
	for yield(a) {
		a, b = b, a+b
	}
}

func apply[T, U any](seq iter.Seq[T], f func(T) U) iter.Seq[U] {
	return func(yield func(U) bool) {
		for v := range seq {
			if !yield(f(v)) {
				return
			}
		}
	}
}

func mixedLabels() int {
	n := 0
loop:
	for i := 0; i < 4; i++ {
		for v := range count(4) {
			if v == 2 {
				continue loop
			}
			if i == 2 {
				break loop
			}
			n += 10*i + v
		}
	}
	return n
}

func main() {
	for v := range count(3) {
		println(v)
	}
	for range count(2) {
		println("tick")
	}
	println(find(4))
	println(find(40))
	for _, v := range nested() {
		println(v)
	}
	println(deferred(), mixedLabels())

	t := &tree{&tree{nil, nil, 1}, &tree{&tree{nil, nil, 3}, nil, 4}, 2}
	sum := 0
	for v := range t.All() {
		if v == 4 {
			break
		}
		sum += v
	}
	println(sum)
	for d, v := range t.Walk {
		println(d, v)
	}
	var kept []point
	var ptrs []*point
	for i, p := range points {
		p.Y += i
		kept = append(kept, p)
		ptrs = append(ptrs, &p)
	}
	println(kept[0].X, kept[2].X, kept[2].Y, ptrs[0].X, ptrs[2].X)
	for v := range fib {
		if v > 50 {
			println(v)
			break
		}
	}
	var i int
	for i = range count(4) {
	}
	println(i)
	var fs []func() int
	for v := range count(3) {
		v *= 2
		fs = append(fs, func() int { return v })
	}
	println(fs[0](), fs[2]())

	m := map[string]int{"b": 2, "a": 1, "c": 3}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		println(k, m[k])
	}
	total := 0
	for v := range maps.Values(m) {
		total += v
	}
	for _, v := range maps.All(m) {
		total += v
	}
	println(total)
	s := []string{"x", "y", "z"}
	for v := range slices.Values(s) {
		if v == "y" {
			continue
		}
		println(v)
	}
	for i, v := range slices.Backward(s) {
		println(i, v)
	}
	for i := range slices.All(s) {
		println(i)
	}
	doubled := slices.Collect(apply(slices.Values([]int{1, 2, 3}), func(n int) int { return n * 2 }))
	println(len(doubled), doubled[2], len(maps.Collect(maps.All(m))))
	println(slices.Max(doubled), slices.Equal(doubled, []int{2, 4, 6}), len(slices.Compact([]int{1, 1, 2})), len(slices.Concat(doubled, doubled)))
	println(len(slices.DeleteFunc([]int{1, 2, 3}, func(n int) bool { return n%2 == 1 })))
}
