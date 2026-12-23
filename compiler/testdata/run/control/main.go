package main

func classify(n int) string {
	switch {
	case n < 0:
		return "neg"
	case n == 0:
		return "zero"
	case n < 10, n == 100:
		return "small"
	default:
		return "big"
	}
}

func fall(n int) string {
	out := ""
	switch n {
	case 1:
		out += "one "
		fallthrough
	case 2:
		out += "two "
	case 3, 4:
		out += "three/four "
		if n == 4 {
			break
		}
		out += "only three "
	default:
		out += "other "
	}
	return out
}

func next(n *int) int { *n++; return *n }

func main() {
	for _, n := range []int{-1, 0, 5, 100, 50} {
		println(classify(n))
	}
	for n := 1; n <= 5; n++ {
		println(fall(n))
	}
outer:
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if j == 2 {
				continue outer
			}
			if i == 2 {
				break outer
			}
			println(i, j)
		}
	}
	i := 0
	for i < 3 {
		i++
	}
	for {
		i++
		if i > 5 {
			break
		}
	}
	println(i)
	for i, j := 0, 10; i < j; i, j = i+1, j-2 {
		println(i, j)
	}
	x := 1
	{
		x := x + 1
		x++
		println(x)
	}
	println(x)
	if x := x * 10; x > 5 {
		println("x", x)
	} else if y := x + 1; y > 2 {
		println("y", y)
	}
	n := 0
	switch v := next(&n); v {
	case next(&n):
		println("no")
	case next(&n) - 2:
		println("yes", n)
	}
	for i := range 3 {
		i *= 2
		println(i)
	}
	k := 3
	for range k {
		k++
	}
	println(k)
	var fs []func() int
	for i := 0; i < 3; i++ {
		fs = append(fs, func() int { return i })
	}
	println(fs[0](), fs[1](), fs[2]())
	func() {
		if k > 2 {
			return
		}
		println("unreachable")
	}()
	switch {
	}
	a, b := 1, 2
	a, b = b, a+b
	println(a, b)
}
