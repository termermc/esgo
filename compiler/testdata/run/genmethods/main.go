package main

import (
	"errors"
	"strconv"
)

type base struct {
	name   string
	accept func(string) error
}

type Field[T any] struct {
	*base
	value T
}

func (f *Field[T]) Value() T { return f.value }

type Form struct{ fields []*base }

// Its type argument is inferred.
func (f *Form) Add[T any](name string, parse func(string) (T, error)) *Field[T] {
	field := &Field[T]{base: &base{name: name}}
	field.accept = func(s string) error {
		v, err := parse(s)
		if err == nil {
			field.value = v
		}
		return err
	}
	f.fields = append(f.fields, field.base)
	return field
}

type Pair[A, B any] struct {
	a A
	b B
}

// Both the receiver and the method have type parameters that need hidden arguments.
func (p *Pair[A, B]) Zero[C, D any](sep string, more ...string) (B, D, string) {
	var b B
	var d D
	for _, m := range more {
		sep += m
	}
	return b, d, sep
}

func (p Pair[A, B]) With[C any](c C) Pair[A, C] { return Pair[A, C]{p.a, c} }

// Calls another generic method with its own type parameters.
func (p *Pair[A, B]) Twice[C any]() (C, B) {
	b, c, _ := p.Zero[A, C]("")
	return c, b
}

type Named interface{ Name() string }

type Cat struct{ n int }

func (c Cat) Name() string  { return "cat " + strconv.Itoa(c.n) }
func (c *Cat) Grow() string { c.n++; return "grown " + strconv.Itoa(c.n) }

type Dog struct{ s string }

func (d *Dog) Name() string { return "dog " + d.s }

type Shop struct{ log []string }

func (s *Shop) Say[T Named](v T) string      { return v.Name() }
func (s Shop) Make[T any]() T                { var v T; return v }
func (s *Shop) Is[T comparable](a, b T) bool { return a == b }

// Changes its receiver, so a struct that was assigned before must have been copied.
type Counter struct{ n int }

func (c *Counter) Bump[T any](v T) T { c.n++; return v }

func bumps(c Counter) int {
	before := c
	c.Bump[int](1)
	c.Bump("x")
	return c.n*10 + before.n
}

func reads(c *Counter) (int, int) {
	old := *c
	c.Bump[string]("y")
	return old.n, c.n
}

type Outer struct{ Shop }

// Satisfies Named, and has a generic method that no interface can have.
type Both struct{ x int }

func (b Both) Name() string           { return "both" }
func (b Both) As[T any](v T) (int, T) { return b.x, v }

func say(n Named) string { return n.Name() }

func (s *Shop) Defer[T any](v T, f func(T)) { f(v) }

func deferred(s *Shop) {
	n := 1
	defer s.Defer(n, func(n int) { println("deferred", n) })
	defer s.Defer[string]("explicit", func(s string) { println(s) })
	n = 2
	println("body", n)
}

type Tree[K comparable, V any] struct{ m map[K]V }

func (t *Tree[K, V]) Map[W any](f func(K, V) W) []W {
	var out []W
	for _, k := range []K{} {
		out = append(out, f(k, t.m[k]))
	}
	for k, v := range t.m {
		out = append(out, f(k, v))
	}
	return out
}

func (t *Tree[K, V]) Get[W any](k K, conv func(V) W) W {
	v, ok := t.m[k]
	if !ok {
		var none W
		return none
	}
	return conv(v)
}

func parseBool(s string) (bool, error) {
	if s != "true" {
		return false, errors.New("no")
	}
	return true, nil
}

func main() {
	f := &Form{}
	n := f.Add("n", strconv.Atoi)
	b := f.Add[bool]("b", parseBool)
	println(n.accept("4") == nil, n.Value(), b.accept("x") != nil, b.Value(), len(f.fields), f.fields[1].name)

	p := &Pair[int, string]{1, "one"}
	s, x, sep := p.Zero[bool, int]("a", "b", "c")
	println(s == "", x, sep)
	c, d := p.Twice[*Cat]()
	println(c == nil, d == "")
	w := p.With(Cat{3}).With(2.5)
	println(w.a, w.b)

	shop := &Shop{}
	println(shop.Say(Cat{1}), shop.Say(&Dog{"rex"}), shop.Say[Named](Cat{2}))
	cat := shop.Make[Cat]()
	println(cat.Grow(), shop.Make[string]() == "", shop.Make[*Dog]() == nil, shop.Is(1, 1), shop.Is("a", "b"))
	println(Outer{}.Make[int](), (&Outer{}).Say(Cat{5}))

	println(bumps(Counter{5}))
	c1 := &Counter{1}
	a1, a2 := reads(c1)
	println(a1, a2)

	// Not called at once.
	say1 := shop.Say[Cat]
	var say2 func(*Dog) string = shop.Say
	mk := (*Shop).Make[Cat]
	zero := shop.Make[Cat]
	z := zero()
	z.Grow()
	println(say1(Cat{6}), say2(&Dog{"b"}), mk(shop).n, z.n, zero().n)
	println((*Counter).Bump[int](c1, 9), c1.n)
	bump := c1.Bump[int]
	bump(1)
	println(c1.n)

	both := Both{7}
	i, str := both.As("s")
	println(say(both), i, str)
	deferred(shop)

	t := &Tree[string, int]{map[string]int{"a": 1}}
	println(len(t.Map(func(k string, v int) string { return k })), t.Map(func(k string, v int) Pair[string, int] { return Pair[string, int]{k, v} })[0].b)
	println(t.Get("a", strconv.Itoa), t.Get("z", func(int) Cat { return Cat{1} }).n)
}
