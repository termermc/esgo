package main

import (
	"slices"
	"strings"
)

type item struct{ n int }

// parser pushes to its fields, since nothing else refers to them.
type parser struct {
	items []item
	stack []int
	names []string
}

func (p *parser) add(n int) *item {
	p.items = append(p.items, item{n})
	p.stack = append(p.stack, n, n)
	return &p.items[len(p.items)-1]
}

func (p *parser) reset() {
	clear(p.items)
	p.items = recycle(p.items)
	p.stack = p.stack[:0]
}

func recycle[T any](s []T) []T {
	if cap(s) > 1000 {
		return nil
	}
	return s[:0]
}

func (p *parser) loop() {
	for i, x := range p.items {
		if i < 3 {
			p.add(x.n + 10)
		}
	}
	for i := range p.items {
		if len(p.items) < 12 {
			p.add(i)
		}
	}
	for range p.stack {
		if len(p.stack) < 30 {
			p.stack = append(p.stack, 1)
		}
	}
}

// getter hands out its slice, so appending must not change what others hold.
type getter struct{ list []int }

func (g *getter) get() []int { return g.list }

// value is copied, which shares its slice.
type value struct{ list []int }

func (v *value) add(n int) { v.list = append(v.list, n) }

type outer struct {
	v value
	k [2]value
}

type taken struct{ list []int }

func (t *taken) set(s []int) { t.list = s }

type built struct{ list []string }

func build(n int) *built {
	var list []string
	for i := range n {
		list = append(list, strings.Repeat("x", i))
	}
	return &built{list: list}
}

type swapped struct{ a, b []int }

type captured struct{ list []int }

type generic[T any] struct{ list []T }

func (g *generic[T]) push(x ...T) { g.list = append(g.list, x...) }

type inner struct{ list []int }

type embedding struct {
	inner
	other *inner
}

var global []int

var leaked []int

func leak() []int { return leaked }

func main() {
	clearInPlace()
	p := &parser{}
	p.add(1)
	p.add(2)
	first := &p.items[0]
	first.n = 5
	println(p.items[0].n, len(p.stack))
	p.loop()
	println(len(p.items), len(p.stack), p.items[len(p.items)-1].n)
	first = &p.items[0]
	old := p.items[:1]
	p.reset()
	println(first.n, old[0].n, len(p.items), len(p.stack))
	p.add(3)
	println(len(old), p.items[0].n)
	p.names = append(p.names, "b", "a")
	slices.Sort(p.names)
	p.names = append(p.names, p.names...)
	println(strings.Join(p.names, ","))

	g := &getter{}
	g.list = append(g.list, 1)
	got := g.get()
	g.list = append(g.list, 2)
	println(len(got), len(g.list))

	v := value{}
	v.add(1)
	w := v
	v.add(2)
	w.add(3)
	println(len(v.list), len(w.list), v.list[1], w.list[1])
	o := outer{}
	o.v.add(1)
	o.k[1].add(1)
	q := o
	o.v.add(2)
	o.k[1].add(2)
	println(len(q.v.list), len(q.k[1].list), len(o.v.list))

	t := &taken{}
	mine := []int{1, 2}
	t.set(mine)
	t.list = append(t.list, 3)
	println(len(mine), len(t.list))

	b := build(3)
	b.list = append(b.list, "end")
	println(len(b.list), b.list[3])

	s := &swapped{a: []int{1}}
	s.a, s.b = s.b, s.a
	hold := s.b
	s.b = append(s.b, 2)
	println(len(hold), len(s.a), len(s.b))

	c := &captured{}
	f := func() []int { return c.list }
	c.list = append(c.list, 1)
	before := f()
	c.list = append(c.list, 1)
	println(len(before))

	var gs generic[string]
	gs.push("a", "b")
	gs.push(gs.list...)
	println(len(gs.list))

	e := embedding{other: &inner{}}
	e.list = append(e.list, 1)
	e.other.list = append(e.other.list, 1, 2)
	e.inner.list = append(e.inner.list, 2)
	println(len(e.list), len(e.other.list))

	for i := range 5 {
		global = append(global, i)
		if i < 2 {
			leaked = append(leaked, i)
		}
	}
	l := leak()
	leaked = append(leaked, 9)
	println(len(global), len(l), len(leaked))

	// Too many elements for function arguments.
	many := make([]int, 300000)
	var all []int
	all = append(all, many...)
	global = append(global, many...)
	println(len(all), len(global))

	list := slices.Concat([]item{{1}}, p.items)
	list[1].n = 100
	println(len(list), p.items[0].n)
}

type cell struct {
	n     int
	name  string
	parts []int
	inner item
	next  *cell
	_     int
}

// clearInPlace clears structs that have pointers to them.
func clearInPlace() {
	cells := []cell{{n: 1, name: "a", parts: []int{1}, inner: item{2}}, {n: 3}}
	p := &cells[0]
	p.next = &cells[1]
	clear(cells)
	println(p.n, p.name == "", len(p.parts), p.inner.n, p.next == nil, len(cells))
	p.n = 5
	cells[1].n = 6
	println(cells[0].n, cells[1].n)
	deferClear(cells)
	println(p.n, cells[1].n)
	var none []cell
	clear(none)
}

func deferClear(cells []cell) {
	defer clear(cells)
	println("before", cells[0].n)
}
