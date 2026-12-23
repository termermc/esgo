// Command refs tests assigning //js:ref structs and storing promises.
package main

import "pkg.termer.net/esgo/meta"

//js:ref
type item struct{ name string }

func (i *item) rename(s string) { i.name = s }

type slot struct {
	item item
	wait meta.Promise[int]
}

type pair struct{ a, b point }

type point struct{ x int }

func grow(p *point) { p.x++ }

func main() {
	first := item{"first"}
	s := &slot{item: first}
	p := &s.item
	println(p.name)
	old := s.item
	s.item = item{"second"}
	println(old.name, first.name, s.item.name)

	s.wait = meta.Async(func() int { return 3 })
	again := s.wait
	println(meta.MustAwait(again), meta.MustAwait(s.wait))

	v := pair{point{1}, point{2}}
	q := &v.a
	v.a = v.b
	grow(q)
	println(v.a.x, v.b.x)
	made := item{"x"}
	made.rename("y")
	println(made.name)
}
