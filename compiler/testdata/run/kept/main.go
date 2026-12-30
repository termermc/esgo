// Command kept tests generic functions that keep their arguments.
package main

import (
	"encoding/json/v2"
	"slices"
)

type point struct {
	X    int `json:"x"`
	Name string
}

func (p point) show() { println(p.X, p.Name) }

// A package variable with an initializer must not affect the functions after it.
var start = func() int { return 1 }()

type box[T any] struct{ v T }

func (b *box[T]) get() T  { return b.v }
func (b *box[T]) set(v T) { b.v = v }

func newBox[T any](v T) *box[T] { return &box[T]{v} }

func rebox[U any](v U) *box[U] { return newBox(v) }

func later[T any](v T) func() T { return (&holder[T]{&v}).get }

type holder[T any] struct{ p *T }

func (h *holder[T]) get() T { return *h.p }

func (h *holder[T]) decode(text string) error {
	next := new(T)
	if err := json.Unmarshal([]byte(text), next); err != nil {
		return err
	}
	h.p = next
	return nil
}

func hold[T any](v T) *holder[T] { return &holder[T]{p: &v} }

func decode[T any](text string) (T, bool) {
	var v T
	err := json.Unmarshal([]byte(text), &v)
	return v, err == nil
}

func main() {
	p := point{start, "p"}
	b := newBox(p)
	c := rebox(p)
	p.X = 2
	b.get().show()
	c.get().show()
	b.set(p)
	p.X = 3
	b.get().show()
	got := b.get()
	got.X = 9
	b.get().show()

	f := later(p)
	h := hold(p)
	p.X = 4
	f().show()
	h.get().show()
	println(h.decode(`{"x": 5, "Name": "five"}`) == nil, h.decode(`{`) != nil)
	h.get().show()

	v, ok := decode[point](`{"x": 6}`)
	v.show()
	println(ok)

	n := newBox(1)
	n.set(n.get() + 1)
	println(n.get(), hold("s").get())
	list := []*box[point]{newBox(p), newBox(point{7, "fresh"})}
	p.X = 8
	println(slices.IndexFunc(list, func(b *box[point]) bool { return b.get().X == 4 }), list[1].get().X)
}
