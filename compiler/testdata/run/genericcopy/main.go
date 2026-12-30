// Command genericcopy copies and compares generic structs, whose type arguments matter for
// that.
package main

import (
	"encoding/json/v2"

	"pkg.termer.net/esgo/compiler/testdata/run/genericcopy/a"
	"pkg.termer.net/esgo/compiler/testdata/run/genericcopy/box"
	"pkg.termer.net/esgo/compiler/testdata/run/genericcopy/x"
)

type User struct {
	Name string
	At   box.Point
}

// Shared is never copied.
//
//js:ref
type Shared struct{ N int }

// Holder is not generic, but has generic structs.
type Holder struct {
	Box  box.Box[User]
	List [2]box.Box[int]
}

type Err[T any] struct{ V T }

func (e Err[T]) Error() string { return "err" }

type List[T any] struct {
	Items []T
	Total int
}

func user(name string) box.Box[User] { return box.Box[User]{V: User{Name: name}, N: 1} }

func copies() {
	a := user("a")
	b := a
	b.V.Name, b.V.At.X, b.N = "b", 5, 2
	println(a.V.Name, a.V.At.X, a.N, b.V.Name, b.V.At.X, b.N)

	c := box.Box[[2]int]{}
	d := c
	d.V[0] = 5
	println(c.V[0], d.V[0])

	two := box.Two[box.Point, User]{}
	other := two
	other.A.V.X, other.B[1].V.Name = 1, "x"
	println(two.A.V.X, two.B[1].V.Name == "", other.A.V.X, other.B[1].V.Name)

	h := Holder{Box: a}
	i := h
	i.Box.V.Name, i.List[0].V = "i", 3
	println(h.Box.V.Name, a.V.Name, h.List[0].V, i.Box.V.Name, i.List[0].V)

	list := []box.Box[User]{a, b}
	first := list[0]
	first.V.Name = "first"
	for _, x := range list {
		x.V.Name = "loop"
	}
	println(list[0].V.Name, first.V.Name)

	s := box.Box[Shared]{V: Shared{1}}
	t := s
	t.N = 4
	println(s.N, t.V.N)

	e := Err[User]{User{Name: "e"}}
	f := e
	f.V.Name = "f"
	println(e.V.Name, f.V.Name, error(e).Error())

	l := List[User]{Items: []User{{Name: "l"}}}
	m := l
	m.Total = 1
	println(l.Total, m.Total, m.Items[0].Name)
}

func next() box.Key[User] {
	calls++
	return box.Key[User]{In: user("n"), S: "s"}
}

var calls int

func compares() {
	println(user("a") == user("a"), user("a") == user("b"), user("a") != user("b"))
	a, b := user("a"), user("a")
	println(a == b, box.Box[int]{V: 1} == box.Box[int]{V: 1}, box.Box[int]{V: 1} == box.Box[int]{V: 2})
	b.V.At.Y = 1
	println(a == b)
	same := next() == next()
	println(same, calls)
	println(next() == box.Key[User]{In: user("n")})
	println(box.Box[any]{V: 1} == box.Box[any]{V: 1}, box.Box[any]{V: 1} == box.Box[any]{V: "1"})
	println(box.Box[Shared]{V: Shared{1}} == box.Box[Shared]{V: Shared{1}})
	type both struct{ A, B box.Box[box.Point] }
	x, y := both{}, both{}
	println(x == y)
	y.B.V.X = 1
	println(x == y)
	p, q := &User{}, &User{}
	println(box.Box[*User]{V: p} == box.Box[*User]{V: q}, box.Box[*User]{V: p} == box.Box[*User]{V: p})
}

// zeros needs zero values and a decoder, which is one argument.
func zeros[T any](text string) ([]T, T, T, map[string]T) {
	list := make([]T, 3)
	var v, none T
	_ = json.Unmarshal([]byte(text), &v)
	clear(list)
	m := map[string]T{}
	return list, v, none, m
}

// b has names that generated functions use too.
type b struct {
	A a.P
	X x.P
}

//js:typed
type x_ struct{ B b }

func names() {
	first := []b{{X: x.P{X: 1}}}
	second := first[0]
	println(second == first[0], box.Box[b]{V: second} == box.Box[b]{V: first[0]})
	second.A.X = 2
	println(second == first[0], first[0].A.X)
	one := x_{second}
	two := one
	two.B.X.Y = 3
	println(one == two, one.B.X.Y)
}

func main() {
	names()
	copies()
	compares()
	users, z, none, m := zeros[User](`{"Name":"z"}`)
	println(users[0].Name == "", z.Name, users[2].At.X, none.Name == "", m["y"].Name == "")
	users[0].Name = "changed"
	println(users[2].Name == "")
	nums, five, zero, _ := zeros[int](`5`)
	println(nums[0], nums[2], five, zero)
	_, bad, _, _ := zeros[User](`{`)
	println(bad.Name == "")
}
