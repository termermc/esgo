package main

var log string

func note(s string, n int) int { log += s; return n }

type T struct{ A, B int }

func main() {
	t := T{A: note("a", 1), B: note("b", 2)}
	println(log, t.A, t.B)
	log = ""
	x := note("x", 1) + note("y", 2)*note("z", 3)
	println(log, x)
	log = ""
	if note("l", 1) == 2 && note("r", 1) == 1 {
		println("no")
	}
	println(log)
	i := 0
	s := []int{0, 0, 0}
	i, s[0] = 2, 5
	println(i, s[0], s[2])
	a, b, c := 1, 2, 3
	a, b, c = c, a, b
	println(a, b, c)
	v := 1
	v, w := v+1, v+2
	println(v, w)
}
