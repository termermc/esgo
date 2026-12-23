package main

import "strconv"

type Point struct{ X, Y int }

type Shape interface {
	// Without this, any implementation could change the caller's structs.
	//
	//js:readonly
	Area() int
	Grow()
}

type Square struct{ Side int }

func (s *Square) Area() int { return s.Side * s.Side }
func (s *Square) Grow()     { s.Side++ }

//js:readonly
type Format func(n int) string

// Area and format change nothing, so p is not copied.
func describe(p Point, s Shape, format Format) string {
	area := format(s.Area())
	return area + " at " + format(p.X) + "," + format(p.Y)
}

// Grow could change anything, so p is copied.
func grow(p Point, s Shape) int {
	s.Grow()
	return p.X
}

// This changes nothing itself, but f could. Callers look at what they pass.
//
//js:readonly
func twice(f func() int) int { return f() + f() }

func sum(p Point) int {
	y := p.Y
	n := twice(func() int { return y })
	return n + p.X
}

func changed(p Point, q *Point) int {
	n := twice(func() int { q.X++; return q.X })
	return n + p.X
}

func main() {
	p := Point{1, 2}
	s := &Square{3}
	println(describe(p, s, strconv.Itoa))
	println(grow(p, s), s.Area())
	println(sum(p), changed(p, &p), p.X)
}
