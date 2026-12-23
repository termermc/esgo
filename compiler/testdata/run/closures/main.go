package main

func counter() (func() int, func()) {
	n := 0
	return func() int { n++; return n }, func() { n = 0 }
}

type Handler func(string) string

func chain(hs ...Handler) Handler {
	return func(s string) string {
		for _, h := range hs {
			s = h(s)
		}
		return s
	}
}

type Obj struct {
	Name string
	cb   func()
}

func (o *Obj) Hello(greet string) string { return greet + " " + o.Name }

func variadic(prefix string, xs ...int) int {
	if len(prefix) > 3 {
		xs[0] = 100
	}
	return len(xs)
}

func divmod(a, b int) (q, r int) {
	q = a / b
	r = a % b
	return
}

func add(a, b int) int { return a + b }

func main() {
	next, reset := counter()
	next()
	println(next())
	reset()
	println(next())
	h := chain(func(s string) string { return s + "1" }, func(s string) string { return s + "2" })
	println(h("x"))
	o := &Obj{Name: "obj"}
	f := o.Hello
	println(f("hi"))
	o.cb = func() { o.Name = "changed" }
	o.cb()
	println(f("yo"))
	println(variadic("a"), variadic("a", 1, 2), variadic("abcd", []int{1, 2, 3}...))
	println(divmod(17, 5))
	println(divmod(-17, 5))
	println(add(divmod(17, 5)))
	var fact func(n int) int
	fact = func(n int) int {
		if n <= 1 {
			return 1
		}
		return n * fact(n-1)
	}
	println(fact(10))
	q, _ := divmod(9, 2)
	println(q)
	var nilf func()
	println(nilf == nil)
	x := 5
	func(x int) { x++; println(x) }(x)
	println(x)
}
