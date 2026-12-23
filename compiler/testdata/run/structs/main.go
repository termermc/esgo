package main

type Inner struct{ N int }

type Outer struct {
	A, B Inner
	P    *Inner
	Tags []string
}

func (o Outer) Sum() int { return o.A.N + o.B.N }

func (o *Outer) Bump() { o.A.N++ }

func change(o Outer) int {
	o.A.N = 100
	return o.A.N + o.B.N
}

func read(o Outer) int { return o.A.N }

func give() Outer { return Outer{A: Inner{1}, B: Inner{2}, P: &Inner{3}} }

var global = Outer{A: Inner{7}}

func getGlobal() Outer { return global }

type Point struct{ X, Y int }

func swap(p Point) Point {
	p.X, p.Y = p.Y, p.X
	return p
}

type Line struct{ From, To Point }

func main() {
	a := give()
	b := a
	b.A.N = 50
	b.P.N = 60
	println(a.A.N, b.A.N, a.P.N, b.P.N)
	println(change(a), a.A.N)
	a.Bump()
	println(a.A.N, a.Sum(), b.Sum())

	list := []Outer{a, b}
	list[0].A.N = 9
	println(a.A.N, list[0].A.N)
	for _, o := range list {
		o.A.N = -1
	}
	println(list[0].A.N, list[1].A.N)
	for i := range list {
		list[i].A.N = i
	}
	println(list[0].A.N, list[1].A.N, b.A.N)

	x := list[0]
	list[0].A.N = 77
	println(x.A.N)

	g := getGlobal()
	g.A.N = 8
	println(global.A.N, g.A.N)
	global.A.N = 9
	println(getGlobal().A.N, g.A.N)

	p := Point{1, 2}
	q := swap(p)
	println(p.X, p.Y, q.X, q.Y)
	println(p == Point{1, 2}, p == q, p != q)
	l1, l2 := Line{p, q}, Line{p, q}
	println(l1 == l2)
	l1.To.X = 5
	println(l1 == l2, q.X)

	pp := &p
	pp.X = 10
	*pp = Point{Y: 4}
	println(p.X, p.Y)
	p = Point{8, 8}
	println(pp.X, pp.Y)
	c := *pp
	c.X = 1
	println(p.X, c.X)

	m := map[string]Point{"a": p}
	v := m["a"]
	v.X = 1000
	println(m["a"].X, m["zzz"].X)
	m["a"] = v
	v.X = 1
	println(m["a"].X)

	anon := struct {
		Name string
		P    Point
	}{"anon", p}
	anon2 := anon
	anon2.P.X = 3
	println(anon.P.X, anon2.P.X, anon.Name)
	println(read(a))

	var w Line
	inner := &w.From
	inner.X = 3
	w.From = Point{4, 5}
	println(w.From.X, inner.X, inner.Y)
	f := w.From
	w.From.X = 99
	println(f.X)
}
