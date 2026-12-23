package main

type Counter struct{ N int }

func inc(p *int) {
	*p++
}

func main() {
	// x has its address taken, so it is boxed. y does not.
	x, y := 1, 1
	inc(&x)
	y++
	println(x, y)

	// Captured variables need no box.
	total := 0
	add := func(n int) { total += n }
	add(2)
	add(3)
	println(total)

	// A pointer to a field needs an accessor, since there is no box to share.
	c := Counter{}
	inc(&c.N)
	println(c.N)
}
