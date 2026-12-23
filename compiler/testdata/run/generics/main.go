package main

import "strconv"

type Number interface{ ~int | ~float64 }

func Sum[T Number](xs ...T) T {
	var total T
	for _, x := range xs {
		total += x
	}
	return total
}

func Filter[S ~[]E, E any](s S, keep func(E) bool) S {
	var out S
	for _, x := range s {
		if keep(x) {
			out = append(out, x)
		}
	}
	return out
}

func Keys[K comparable, V any](m map[K]V) []K {
	var out []K
	for k := range m {
		out = append(out, k)
	}
	return out
}

type Stack[T any] struct{ items []T }

func (s *Stack[T]) Push(v T) { s.items = append(s.items, v) }

func (s *Stack[T]) Pop() (T, bool) {
	if len(s.items) == 0 {
		var zero T
		return zero, false
	}
	v := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return v, true
}

func (s Stack[T]) Len() int { return len(s.items) }

type Pair[A, B any] struct {
	First  A
	Second B
}

func MakePair[A, B any](a A, b B) Pair[A, B] { return Pair[A, B]{a, b} }

type Stringer interface{ String() string }

type Num int

func (n Num) String() string { return "#" + strconv.Itoa(int(n)) }

func JoinAll[T Stringer](xs []T) string {
	out := ""
	for _, x := range xs {
		out += x.String()
	}
	return out
}

type User struct{ Name string }

func (u *User) String() string { return u.Name }

func At[T any](s []T, i int) T { return s[i] }

func Equal[T comparable](a, b T) bool { return a == b }

func main() {
	println(Sum(1, 2, 3), Sum[int]())
	println(len(Filter([]string{"a", "bb", "cc"}, func(s string) bool { return len(s) > 1 })))
	println(len(Keys(map[string]int{"a": 1, "b": 2})))
	var s Stack[string]
	s.Push("x")
	s.Push("y")
	println(s.Len())
	v, ok := s.Pop()
	println(v, ok)
	s.Pop()
	v, ok = s.Pop()
	println(v == "", ok)
	n := &Stack[int]{}
	n.Push(4)
	i, _ := n.Pop()
	i2, ok2 := n.Pop()
	println(i, i2, ok2)
	p := MakePair("a", 1)
	q := p
	q.Second = 2
	println(p.First, p.Second, q.Second)
	println(JoinAll([]Num{1, 2}), JoinAll([]*User{{"Ann"}, {"Bob"}}))
	println(JoinAll([]Stringer{Num(3), &User{"Cy"}}))
	us := []User{{"Dee"}}
	u := At(us, 0)
	u.Name = "changed"
	println(us[0].Name, u.Name)
	println(Equal(1, 1), Equal("a", "b"))
	at := At[int]
	println(at([]int{5, 6}, 1))
}
