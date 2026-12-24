package main

type T struct {
	f func()
	n int
}
type I interface{ M() }

func (t *T) M()                  { println("M", t.n) }
func (t T) V()                   { println("V", t.n) }
func (t *T) get(s string) func() { println("get", s); return func() { println("got", s) } }
func mk(s string) func()         { println("start", s); return func() { println("end", s) } }
func newT(n int) *T              { println("new", n); return &T{func() { println("f", n) }, n} }
func pair(n int) I               { println("pair", n); return newT(n) }

func variable() { f := func() { println("old") }; defer f(); f = func() { println("new") } }
func field()    { t := newT(1); defer t.f(); t.f = func() { println("new f") } }
func ptr()      { t := newT(2); defer t.M(); t = newT(3) }
func iface()    { var i I = newT(4); defer i.M(); i = newT(5) }
func chain()    { defer newT(6).M(); println("body") }
func chain2()   { defer pair(7).M(); println("body") }
func method()   { defer newT(8).get("x")(); println("body") }
func index() {
	fs := []func(){func() { println("i0") }}
	defer fs[0]()
	fs[0] = func() { println("i1") }
}
func value() { t := T{n: 9}; defer t.V(); t.n = 10; println("body") }
func litcall() {
	defer func() func() { println("outer"); return func() { println("inner") } }()()
	println("body")
}
func args(n int) {
	defer func(n int) func(int) { println("a", n); return func(m int) { println("b", m) } }(n)(n + 1)
	n = 50
	println("body")
}
func param(f func()) { defer f(); f = nil }
func loop() {
	for i := range 3 {
		defer mk(string(rune('a' + i)))()
	}
	println("body")
}

var g = func() { println("g old") }

func global()                          { defer g(); g = func() { println("g new") } }
func rec() (s string)                  { defer func() { recover(); s = "r" }(); defer mk("r")(); panic("x") }
func genericM[P interface{ M() }](p P) { defer p.M(); println("body") }
func methodVal()                       { t := newT(11); m := t.M; defer m(); m = nil }

func methodExpr() { t := newT(13); defer (*T).M(t); t = newT(14); println("body") }
func derefs() {
	f := func() { println("d old") }
	p := &f
	defer (*p)()
	*p = func() { println("d new") }
}

//js:typed
type box struct{ get func() func() }

func asserts() {
	var x any = box{func() func() { println("x"); return func() { println("x end") } }}
	defer x.(box).get()()
	x = nil
	println("body")
}
func inst()                      { defer gen[int]("s")(); defer show[string]("q"); println("body") }
func gen[X any](s string) func() { println("gen", s); return func() { println("gend", s) } }
func show[X any](x string)       { println("show", x) }
func mapped()                    { m := map[string]func(){"a": func() { println("m old") }}; defer m["a"](); m["a"] = nil }
func paren()                     { defer (mk("p"))(); println("body") }
func panics() (s string) {
	defer func() { s = recover().(string) }()
	defer func() func() { panic("early") }()()
	println("not here")
	return ""
}
func structField() { t := T{n: 1, f: func() { println("s old") }}; defer t.f(); t.f = nil }

//js:async
type job func()

func spawn() {
	done := make(chan bool)
	fs := []job{func() { println("go old"); done <- true }}
	go fs[0]()
	fs[0] = nil
	<-done
	go spawner("s")()
	go func() { done <- true }()
	println("spawned")
	<-done
	fs[0] = func() { println("deferred job"); done <- true }
	func() {
		go func() { <-done; println("received"); done <- true }()
		defer fs[0]()
		fs[0] = nil
	}()
	<-done
}
func spawner(s string) func() { println("spawner"); return func() { s += "x" } }
func waits()                  { c := make(chan int, 1); defer later(c)(); println("body") }
func later(c chan int) func() { c <- 1; println("waited", <-c); return func() { println("late end") } }

func main() {
	for i, f := range []func(){variable, field, ptr, iface, chain, chain2, method, index, value, litcall, func() { args(1) }, func() { param(func() { println("p") }) }, loop, global, func() { println(rec()) }, func() { genericM(newT(12)) }, methodVal, methodExpr, derefs, asserts, inst, mapped, paren, func() { println(panics()) }, structField} {
		println("#", i)
		f()
	}
	spawn()
	waits()
}
