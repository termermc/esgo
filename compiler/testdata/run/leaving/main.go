package main

import "errors"

var log string

func several(n int) (out int) {
	defer func() { log += "a" }()
	defer func() { out *= 2 }()
	if n < 0 {
		return -1
	}
	for i := range 5 {
		for {
			if i == n {
				return i * 10
			}
			break
		}
	}
	return 100
}

func unnamed(n int) (int, error) {
	defer func() { log += "b" }()
	defer func() { log += "c" }()
	if n == 1 {
		return 5, errors.New("one")
	}
	switch n {
	case 2:
		return 6, nil
	}
	return 7, nil
}

func bare(n int) (a, b string) {
	defer func() {
		if r := recover(); r != nil {
			b = "recovered " + r.(string)
		}
	}()
	a = "set"
	if n == 0 {
		return
	}
	if n == 1 {
		return "x", "y"
	}
	if n == 2 {
		panic("two")
	}
	b = "end"
	return
}

func nothing(n int) {
	defer func() { recover() }()
	if n > 0 {
		log += "d"
		return
	}
	log += "e"
}

func inLoop(n int) (sum int) {
	for i := range n {
		defer func() { sum += i }()
		if i == 2 {
			return 100
		}
	}
	return 0
}

func pointed(n int) (p struct{ X int }) {
	q := &p
	defer func() { q.X++ }()
	defer func() { log += "f" }()
	if n > 0 {
		return struct{ X int }{n}
	}
	return
}

func main() {
	println(several(-1), several(3), several(9))
	for i := range 4 {
		v, err := unnamed(i)
		println(v, err != nil)
	}
	for i := range 4 {
		println(bare(i))
	}
	nothing(0)
	nothing(1)
	println(inLoop(1), inLoop(5), pointed(4).X, pointed(0).X)
	println(log)
}
