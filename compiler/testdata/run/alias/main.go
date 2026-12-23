package main

import "slices"

//js:typed
type P struct{ X int }

type Holder struct {
	P   P
	Ptr *P
}

func keep(p P) func() int { return func() int { return p.X } }

func identity(p P) P { return p }

func appendTo(list []P, p P) []P { return append(list, p) }

func (h *Holder) Get() P { return h.P }

func (p P) With(x int) P { p.X = x; return p }

func (p P) Show() int { return p.X }

func hold(p P) any { return p }

type Shower interface{ Show() int }

func two(p P) (P, P) { return p, p }

func modifyDuring(list []P) int {
	total := 0
	for _, p := range list {
		list[0].X = 50
		total += p.X
	}
	return total
}

func byRef(p *P) P {
	old := *p
	p.X = 99
	return old
}

func main() {
	p := P{1}
	f := keep(p)
	p.X = 2
	println(f())

	q := identity(p)
	q.X = 3
	println(p.X, q.X)

	list := appendTo(nil, p)
	p.X = 4
	println(list[0].X)

	h := Holder{P: p, Ptr: &p}
	p.X = 5
	println(h.P.X, h.Ptr.X)
	g := h.Get()
	g.X = 6
	println(h.P.X, g.X)
	println(p.With(7).X, p.X)

	var s Shower = p
	p.X = 8
	println(s.Show())
	sp := s.(P)
	sp.X = 9
	println(s.Show(), sp.X)
	p.X = 10

	v := hold(p)
	p.X = 11
	println(v.(Shower).Show())

	a, b := two(p)
	a.X = 12
	println(a.X, b.X, p.X)

	println(modifyDuring([]P{{1}, {2}}))
	r := P{1}
	println(byRef(&r).X, r.X)

	x, y := P{1}, P{2}
	x, y = y, x
	x.X = 100
	println(x.X, y.X)

	m := map[string]P{}
	m["a"] = x
	x.X = 101
	println(m["a"].X)
	for _, e := range m {
		e.X = 0
		println(e.X, m["a"].X)
	}
	arr := [2]P{{1}, {2}}
	brr := arr
	brr[0].X = 5
	println(arr[0].X, brr[0].X)
	h2 := h
	h2.P.X = 77
	h2.Ptr.X = 78
	println(h.P.X, h.Ptr.X)
	func(p P) { p.X = 1000 }(p)
	println(p.X)
	cloned := slices.Clone(list)
	cloned[0].X = 4321
	println(list[0].X, cloned[0].X)
	nums := [3]int{1, 2, 3}
	for i, n := range nums {
		nums[2] = 50
		println(i, n)
	}
	for _, n := range &nums {
		nums[2] = 60
		println(n)
	}
	copies := append([]P(nil), list...)
	copies[0].X = 1234
	println(list[0].X)
	ptrs := []*P{&list[0]}
	ptrs[0].X = 55
	println(list[0].X)
	z := list[0]
	list[0].X = 56
	println(z.X)
	still := P{321}
	fn := still.Show
	p.X = 500
	println(p.Show())
	println(fn())
	ch := h
	ch.P = P{9}
	println(h.P.X, ch.P.X)
	w := struct{ In P }{p}
	in := w.In
	w.In.X = 3
	println(in.X, w.In.X)
}
