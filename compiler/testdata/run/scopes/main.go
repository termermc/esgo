package main

func pair(n int) (int, bool) { return n, n > 1 }

func pick(m map[string]int, k string) int {
	if v, ok := m[k]; ok {
		return v
	} else if v, ok := m["default"]; ok {
		return v * 10
	}
	return -1
}

func usesElse(v any) string {
	if s, ok := v.(string); ok {
		return s
	} else {
		return "[" + s + "]"
	}
}

func reuse() {
	a, ok := pair(1)
	println(a, ok)
	b, ok := pair(2)
	println(b, ok)
	if a, ok := pair(3); ok {
		println(a)
	}
	if a, ok := pair(4); ok && a == 4 {
		println(a)
	}
	println(a)
}

func loops() {
	for i := 0; i < 2; i++ {
		i := i * 10
		println(i)
	}
	n := 3
	for i := range n {
		n = 1
		println(i)
	}
	s := []int{1, 2, 3}
	for i, v := range s {
		s[2] = 10
		if i == 2 {
			println(v)
		}
	}
	for _, s := range []string{"a", "b"} {
		s := s + "!"
		println(s)
	}
	var i int
	for i = 0; i < 5; i++ {
	}
	println(i)
}

func closures() {
	var fs []func()
	for _, s := range []string{"x", "y"} {
		fs = append(fs, func() { println(s) })
	}
	for i := range 2 {
		fs = append(fs, func() { println(i) })
	}
	for _, f := range fs {
		f()
	}
}

func switchScope(n int) {
	switch x := n; x {
	case 1:
		y := "one"
		println(y)
	case 2:
		y := "two"
		println(y)
	}
	switch n {
	case 1:
		for {
			break
		}
		println("after")
	}
	for j := range 3 {
		switch {
		case j == 1:
			continue
		}
		println("j", j)
	}
}

func main() {
	m := map[string]int{"a": 1, "default": 2}
	println(pick(m, "a"), pick(m, "z"), pick(nil, "z"))
	println(usesElse("s"), usesElse(5))
	reuse()
	loops()
	closures()
	switchScope(1)
	switchScope(2)
	println("100%d", 5, "50%")
	x := 1
	{
		y := x
		x := 2
		println(x, y)
	}
	z := x
	if x := z + 1; x == 2 {
		z := x + z
		println(z)
	}
	println(x, z)
}
