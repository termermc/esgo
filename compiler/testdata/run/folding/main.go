package main

import "os"

const (
	client  = true
	server  = false
	system  = "js"
	version = 3
)

type flag bool

const typed flag = false

var calls int

func called(result bool) bool {
	calls++
	println("called", calls)
	return result
}

// Package variables are evaluated in the order of their initializers.
var (
	first  = server && called(true)
	second = client && called(true)
	third  = called(true) || client
	fn     = func() int {
		if server {
			return len(os.Args)
		}
		return 1
	}
)

func early() int {
	if client {
		return 1
	}
	return len(os.Args)
}

func late(n int) int {
	if server {
		return len(os.Args)
	} else if n > 5 {
		return 5
	} else if client {
		n *= 2
	} else {
		return len(os.Args)
	}
	return n
}

func shadows() {
	x := 1
	if x := x + 1; client {
		println(x)
		x := x + 1
		println(x)
	}
	if client {
		x := x + 10
		println(x)
	}
	println(x)
	if x := called(true); server {
		println(x)
	}
}

func conditions(a, b bool) {
	if a && server {
		println(len(os.Args))
	}
	if called(a) && server {
		println(len(os.Args))
	} else {
		println("else")
	}
	if called(a) || client {
		println("then")
	} else {
		println(len(os.Args))
	}
	if !(server && b) && a {
		println("a")
	}
	if !(client && (a || b)) {
		println("neither")
	}
	println(client && b, server || b, a && client, a || client, a && server)
	var f flag = typed && flag(called(a))
	println(f)
	var v any = client && a
	println(v.(bool))
}

func switches(n int, b bool) string {
	switch system {
	case "linux", "darwin":
		println(len(os.Args))
	case "js":
		println("js")
	default:
		println(len(os.Args))
	}
	switch s := n; version {
	case 1, 2:
		println(len(os.Args))
	case 3:
		println("three", s)
		fallthrough
	case 4:
		s := s + 1
		println("four", s)
	case 5:
		println(len(os.Args))
	}
	switch version {
	case 1:
		println(len(os.Args))
	default:
		if b {
			break
		}
		println("not b")
	}
	for i := range 3 {
		switch system {
		case "js":
			if i == 1 {
				continue
			}
			println("i", i)
			break
		}
	}
outer:
	switch {
	case server:
		println(len(os.Args))
	case client:
		for {
			break outer
		}
	}
	switch {
	case server && b:
		println(len(os.Args))
	case n > 10:
		return "big"
	case server:
		println(len(os.Args))
	case n > 5:
		fallthrough
	case server:
		return "medium"
	case client:
		return "small"
	default:
		println(len(os.Args))
	}
	switch version {
	case n:
		return "n"
	case 2:
		println(len(os.Args))
	case 3, 4:
		return "three"
	}
	return "none"
}

func loops() {
	for i := 0; server; i++ {
		println(len(os.Args))
	}
	i := 5
	for i := 0; client; i++ {
		if i > 2 {
			break
		}
	}
	println(i)
empty:
	for server {
		break empty
	}
}

func ends(n int) (out int) {
	defer func() { out++ }()
	if n == 0 {
		return 1
		println(os.Getenv("HOME"))
	}
	{
		return n
	}
	return len(os.Args)
}

func panics() {
	defer func() { println(recover().(string)) }()
	panic("stop")
	println(os.Getenv("HOME"))
}

func closure() func() int {
	if client {
		n := 0
		return func() int { n++; return n }
	}
	type local struct{ n int }
	v := local{len(os.Args)}
	return func() int { return v.n }
}

func main() {
	println(first, second, third, fn())
	println(early(), late(1), late(9))
	shadows()
	conditions(true, false)
	conditions(false, true)
	println(switches(11, true), switches(6, false), switches(3, false))
	loops()
	println(ends(0), ends(4))
	panics()
	f := closure()
	println(f(), f())
	if server {
		println(os.Getenv("HOME"))
	}
}
