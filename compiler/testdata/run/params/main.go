// Struct parameters must not see changes made to the caller's struct.
package main

type In struct{ N int }

type P struct {
	X    int
	In   In
	Arr  [2]int
	List []int
}

type Other struct{ X int }

var global = P{X: 1}

func setGlobal() int { global.X++; return global.X }

func (p P) Get() int { return p.X }

func (p P) After(f func()) int { f(); return p.X }

func pointer(p P, q *P) int { q.X = 5; return p.X }

func whole(p P, q *P) int { *q = P{X: 6}; return p.X }

func nested(p P, q *In) int { q.N = 7; return p.In.N }

func field(p P, q *int) int { *q = 8; return p.X }

func array(p P, q *P) int { q.Arr[1] = 9; return p.Arr[1] }

func callback(p P, f func()) int { f(); return p.X }

func alias(p P, f func()) int { a := p; f(); return a.X }

func aliasTwice(p P, f func()) int { a := p; b := a; f(); return b.X }

func argument(p P) int { return add(p, setGlobal()) }

func receiver(p P) int { return p.plus(setGlobal()) }

func (p P) plus(n int) int { return p.X*1000 + n }

func add(p P, n int) int { return p.X*1000 + n }

func compare(p P, f func() Other, o Other) bool { return o == f() }

func deferred(p P, f func()) {
	defer show(p)
	f()
}

func show(p P) { println("show", p.X) }

func loop(p P) int {
	total := 0
	for range 3 {
		total += p.X
		setGlobal()
	}
	return total
}

func ranged(p P, q *P) int {
	total := 0
	for _, n := range p.Arr {
		q.Arr[1] = 100
		total += n
	}
	return total
}

func rangedCall(p P, f func()) int {
	total := 0
	for i := range p.Arr {
		f()
		total += p.Arr[i]
	}
	return total
}

func rangedList(p P, q *P) int {
	total := 0
	for i := range p.List {
		q.List = nil
		total += i
	}
	for _, n := range p.List {
		q.List = nil
		total += n
	}
	return total
}

func returned(p P, f func()) P { f(); return p }

func condition(p P, f func() bool) int {
	if f() && p.X == 1 {
		return 1
	}
	return 0
}

func post(p P) int {
	n := 0
	for i := 0; i < p.X; setGlobal() {
		i++
		n++
		if n > 20 {
			break
		}
	}
	return n
}

func branches(p P, f func(), a bool) int {
	if a {
		f()
	} else {
		return p.X
	}
	return 0
}

func early(p P, f func(), a bool) int {
	if a {
		f()
		return 0
	}
	return p.X
}

func switched(p P, f func(), n int) int {
	switch n {
	case 0:
		f()
		fallthrough
	case 1:
		return p.X
	}
	return -1
}

func broken(p P, f func()) int {
	for {
		if true {
			f()
			break
		}
	}
	return p.X
}

func labeled(p P, f func()) int {
outer:
	for i := range 2 {
		for {
			if i == 0 {
				f()
				continue outer
			}
			return p.X
		}
	}
	return 0
}

func variadic(ps ...P) int { ps[0].X = 50; return ps[0].X }

func inner(p P, f func()) int {
	g := func(q P) int { p2 := q; f(); return p2.X }
	return g(p)
}

func assigned(p P, f func()) int {
	var a P
	a = p
	f()
	return a.X
}

func pair(p P, f func()) (int, P) {
	a, b := p, 1
	f()
	return b, a
}

func both(p P, q *P) (int, int) {
	q.X, p.X = 70, p.X+1
	return p.X, q.X
}

func main() {
	v := P{X: 1, In: In{1}, Arr: [2]int{1, 2}, List: []int{1, 2, 3}}
	reset := func() { v = P{X: 1, In: In{1}, Arr: [2]int{1, 2}, List: []int{1, 2, 3}} }
	change := func() { v.X = 99; v.Arr[1] = 99 }
	println("pointer", pointer(v, &v))
	reset()
	println("whole", whole(v, &v))
	reset()
	println("nested", nested(v, &v.In))
	reset()
	println("field", field(v, &v.X))
	reset()
	println("array", array(v, &v))
	reset()
	println("callback", callback(v, change))
	reset()
	println("after", v.After(change))
	reset()
	println("alias", alias(v, change))
	reset()
	println("aliasTwice", aliasTwice(v, change))
	reset()
	println("argument", argument(global))
	println("receiver", receiver(global))
	o := Other{1}
	println("compare", compare(v, func() Other { o.X = 2; return Other{1} }, o))
	deferred(v, change)
	reset()
	global.X = 1
	println("loop", loop(global))
	println("ranged", ranged(v, &v))
	reset()
	println("rangedCall", rangedCall(v, change))
	reset()
	println("rangedList", rangedList(v, &v))
	reset()
	r := returned(v, change)
	println("returned", r.X)
	reset()
	println("condition", condition(v, func() bool { change(); return true }))
	reset()
	global.X = 2
	println("post", post(global))
	println("branches", branches(v, change, true), branches(v, change, false))
	reset()
	println("early", early(v, change, false), early(v, change, true))
	reset()
	println("switched", switched(v, change, 0))
	reset()
	println("broken", broken(v, change))
	reset()
	println("labeled", labeled(v, change))
	reset()
	println("variadic", variadic(v), v.X)
	println("inner", inner(v, change))
	reset()
	println("assigned", assigned(v, change))
	reset()
	n, p := pair(v, change)
	println("pair", n, p.X)
	reset()
	a, b := both(v, &v)
	println("both", a, b)
}
