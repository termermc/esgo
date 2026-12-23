package main

import "strings"

type Map struct{ v int }

func (m Map) toString() int { return m.v }

type Object struct{ constructor, prototype int }

var function = "f"

func delete_(v int) int { return v }

func await(async int) int {
	let := async
	return let + 1
}

func Error(this string) string { return "E" + this }

func shadow(strings_ string) string {
	strings := strings.ToUpper(strings_)
	return strings
}

func console(window int) int { return window }

func main() {
	new := 1
	typeof := new + 1
	class := map[string]int{"static": typeof}
	println(class["static"], await(1), function, Error("x"), shadow("a"), console(3))
	var enum, null, undefined, arguments = 1, 2, 3, 4
	println(enum + null + undefined + arguments)
	m := Map{3}
	println(m.toString(), len(map[int]int{1: 1}))
	o := Object{1, 2}
	println(o.constructor + o.prototype)
	err := 1
	if err := err + 1; err > 1 {
		println(err)
	}
	println(err)
	x := 1
	if true {
		x := x
		x++
		println(x)
	}
	for x := range x + 1 {
		println(x)
	}
	main := func() { println("inner") }
	main()
	Math := 9
	println(Math/2, delete_(4))
}
