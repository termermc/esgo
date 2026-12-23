package main

import "errors"

type Res struct{ name string }

func (r *Res) Close() { println("close", r.name) }

func open(name string) *Res { println("open", name); return &Res{name} }

func use() {
	a := open("a")
	defer a.Close()
	b := open("b")
	defer b.Close()
	println("using")
}

func single() int {
	r := open("single")
	defer r.Close()
	if r.name == "single" {
		return 5
	}
	return 6
}

func try(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if e, ok := r.(error); ok {
				err = e
			} else {
				err = errors.New("panic: " + r.(string))
			}
		}
	}()
	f()
	return nil
}

func named() (n int) {
	defer func() { n *= 2 }()
	n = 4
	return n + 1
}

func repanic() (out string) {
	defer func() { out = "outer " + recover().(string) }()
	defer func() {
		r := recover().(string)
		panic("again " + r)
	}()
	panic("first")
}

func loop() {
	for i := range 3 {
		defer func() { println("d", i) }()
	}
}

func main() {
	use()
	println(single())
	println(try(func() {}) == nil)
	println(try(func() { panic("boom") }).Error())
	println(try(func() { panic(errors.New("wrapped")) }).Error())
	println(named())
	println(repanic())
	loop()
	func() {
		defer println("inline")
		println("body")
	}()
	println(try(func() { var m map[string]int; m["a"] = 1 }) != nil)
}
