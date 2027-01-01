// Command variadics inlines functions with variadic parameters.
package main

type point struct{ X, Y int }

func count(xs ...int) int {
	n := 0
	for _, x := range xs {
		n = n*10 + x
	}
	return n
}

func move(ps ...point) int {
	p := ps[0]
	p.X += 10
	return p.X
}

//js:inline
func forward(xs ...int) int { return count(xs...) }

//js:inline
func outer(xs ...int) int { return forward(xs...) }

//js:inline
func prefixed(first int, xs ...int) int { return count(first, len(xs)) + count(xs...) }

//js:inline
func twice(xs ...int) int { return count(xs...) + count(xs...) }

//js:inline
func length(xs ...int) int { return len(xs) }

//js:inline
func first(xs ...int) int { return xs[0] }

//js:inline
func swapped(xs ...int) int { return count(xs[1], xs[0]) }

//js:inline
func add(s []int, xs ...int) []int { return append(s, xs...) }

//js:inline
func list(xs ...int) []int { return xs }

//js:inline
func moved(ps ...point) int { return move(ps...) }

//js:inline
func counter(xs ...int) func() int { return func() int { xs[0]++; return xs[0] } }

//js:inline
func set(xs ...int) { xs[0] = 7 }

//js:inline
func sum[T int | float64](a T, xs ...T) T { return a + xs[0] + xs[1] }

var calls int

func next() int {
	calls++
	println("next", calls)
	return calls
}

func main() {
	a, b := 1, 2
	s := []int{3, 4}
	println("forward", forward(a, b), forward(), forward(s...), forward([]int{a, b}...))
	println("outer", outer(a, b), outer(), outer(s...))
	println("prefixed", prefixed(a, b, 3), prefixed(a), prefixed(a, s...))
	println("twice", twice(a, b), twice(s...))
	println("length", length(a, b), length(), length(s...))
	println("first", first(a, b), first(s...))
	println("swapped", swapped(a, b))
	println("add", len(add(s, a, b)), len(add(s)), add(s, s...)[3], len(s))
	println("sum", sum(1, a, b), sum(0.5, 1, 2))

	// Arguments are evaluated once, in order, even if the body does not use them.
	println("order", forward(next(), next()))
	println("order twice", twice(next(), next()))
	println("order length", length(next(), next()))
	println("order first", first(a, next()))
	println("order swapped", swapped(next(), next()))

	// Only a slice that is passed with ... is shared with the caller.
	l := list(a, b)
	l[0] = 9
	c := counter(b, 3)
	println("counter", c(), c(), b)
	set(a, b)
	println("unchanged", a, b, l[0])
	p := point{1, 2}
	println("moved", moved(p), moved(p, p), p.X)
	a = next()
	println("reassigned", forward(a, b), twice(a, b))
}
