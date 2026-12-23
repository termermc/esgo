// Command checks makes mistakes that esgo only detects in development builds.
package main

//js:typed
type T struct{ X int }

func panics(name string, f func()) {
	defer func() { println(name, recover() != nil) }()
	f()
}

func main() {
	s := []int{1, 2, 3}
	a := [2]int{}
	str := "abc"
	i, zero := 3, 0
	var v any = "text"
	panics("fine", func() { s[2] = s[0] })
	panics("read", func() { println(s[i]) })
	panics("write", func() { s[i] = 1 })
	panics("negative", func() { println(s[zero-1]) })
	panics("array", func() { a[i] = 1 })
	panics("string", func() { println(str[i]) })
	panics("divide", func() { println(1 / zero) })
	panics("remainder", func() { println(1 % zero) })
	panics("divide assign", func() { i /= zero })
	panics("assert", func() { println(v.(bool)) })
	panics("assert struct", func() { println(v.(T).X) })
	panics("nil map", func() { var m map[string]int; m["a"] = 1 })
	panics("nil pointer", func() { var p *T; println(p.X) })
	println(len(s), s[2])
}
