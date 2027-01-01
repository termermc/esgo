package compiler

import (
	"slices"
	"strings"
	"testing"
)

// TestVariadicInline checks that inlined variadic calls do not create a slice.
// Whether they do the same as in Go is tested by testdata/run/variadics.
func TestVariadicInline(t *testing.T) {
	p := newProject(t)
	p.write("main.go", `package main

import "syscall/js"

//js:inline
func log(args ...any) { js.Global().Get("console").Call("log", args...) }

//js:inline
func forward(xs ...int) int { return count(xs...) }

//js:inline
func twice(xs ...int) int { return count(xs...) + count(xs...) }

//js:inline
func length(xs ...int) int { return len(xs) }

//js:inline
func first(xs ...int) int { return xs[0] }

//js:inline
func add(s []int, xs ...int) []int { return append(s, xs...) }

func count(xs ...int) int { return len(xs) }

func next() int { println("next"); return 1 }

func main() {
	a, b := next(), next()
	s := []int{a}
	log("x", a)
	log()
	log(next(), next())
	println("forward", forward(a, b), forward(), forward(s...))
	println("twice", twice(a, b))
	println("read", length(a, b), first(a, b))
	println("add", len(add(s, a, b)))
	println("unused", length(next(), b))
}
`)
	for _, dev := range []bool{false, true} {
		res, err := Compile(p.config(dev), ".")
		if err != nil {
			t.Fatal(err)
		}
		code := res.Files[slices.IndexFunc(res.Files, func(f File) bool { return f.Path == res.Entries[0] })].Code
		lines := []string{
			`console.log()`,
			`console.log("forward", count(a, b), count(), count(...s))`,
			`console.log("twice", count(a, b) + count(a, b))`,
			`console.log("read", 2, a)`,
			`console.log("add", [...s, a, b].length)`,
			`console.log("unused", [next(), b].length)`,
		}
		if dev {
			lines = append(lines, `console.log("x", noMaps(a))`, `console.log(noMaps(next()), noMaps(next()))`)
		} else {
			lines = append(lines, `console.log("x", a)`, `console.log(next(), next())`)
		}
		for _, line := range lines {
			if !strings.Contains(code, line+"\n") {
				t.Errorf("development %t: no %s in\n%s", dev, line, code)
			}
		}
	}
}
