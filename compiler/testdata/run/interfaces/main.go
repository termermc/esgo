package main

import "strconv"

type Shape interface {
	Area() int
	Name() string
}

type Rect struct{ W, H int }

func (r Rect) Area() int    { return r.W * r.H }
func (r Rect) Name() string { return "rect" }

type Square struct {
	Rect
	Label string
}

func (s Square) Name() string { return "square " + s.Label }

type Meters int

func (m Meters) Area() int    { return int(m) }
func (m Meters) Name() string { return "meters" }

type Fn func(int) int

func (f Fn) Area() int    { return f(3) }
func (f Fn) Name() string { return "fn" }

//js:typed
type Tagged struct{ T string }

func show(s Shape) { println(s.Name(), s.Area()) }

func kind(v any) string {
	switch v := v.(type) {
	case nil:
		return "nil"
	case string:
		return "string " + v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case Tagged:
		return "tagged " + v.T
	case Shape:
		return "shape " + v.Name()
	case error:
		return "error"
	}
	return "unknown"
}

func main() {
	shapes := []Shape{Rect{2, 3}, Square{Rect{4, 4}, "big"}, Meters(9), Fn(func(n int) int { return n * n }), &Rect{1, 1}}
	total := 0
	for _, s := range shapes {
		show(s)
		total += s.Area()
	}
	println(total)
	for _, v := range []any{nil, "x", true, false, Tagged{"t"}, Rect{}, 5, Meters(2)} {
		println(kind(v))
	}
	var s Shape
	println(s == nil)
	s = Meters(4)
	println(s == Shape(Meters(4)), s == Meters(5), s != nil)
	var a, b any = 1, 1
	println(a == b, a == "x")
	first := shapes[0]
	f := first.Area
	println(f())
	if t, ok := any("str").(string); ok {
		println(t + strconv.Itoa(len(t)))
	}
	r := Rect{5, 5}
	s = r
	r.W = 100
	println(s.Area())
	g := Rect.Area
	println(g(Rect{2, 2}))
}
