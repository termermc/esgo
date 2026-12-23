package main

import "slices"

type T struct{ s []int }

func add(s []int, n int) []int {
	s = append(s, n)
	return s
}

func fill(s []int) {
	for i := range s {
		s[i] = i * i
	}
}

func show(name string, s []int) {
	print := name
	for i, n := range s {
		if i > 0 {
			print += ","
		}
		print += itoa(n)
	}
	println(print)
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

func main() {
	var s []int
	for i := range 5 {
		s = append(s, i)
	}
	t := s
	s = append(s, 100)
	show("s", s)
	show("t", t)
	fill(t)
	show("t", t)
	u := add(t, 7)
	show("t", t)
	show("u", u)

	a := T{[]int{1, 2}}
	b := a
	b.s = append(b.s, 3)
	println(len(a.s), len(b.s))

	c := slices.Clone(u[1:4])
	c[0] = 42
	show("u", u)
	show("c", c)
	show("sub", u[2:])
	show("sub", u[:2])

	slices.Sort(c)
	show("sorted", c)
	slices.SortFunc(c, func(a, b int) int { return b - a })
	show("reverse", c)
	println(slices.Contains(c, 42), slices.Index(c, 4), slices.Index(c, 5))

	grid := make([][]int, 3)
	for i := range grid {
		grid[i] = make([]int, 3)
		grid[i][i] = 1
	}
	show("row", grid[1])
	names := []string{"pear", "apple", "fig"}
	slices.Sort(names)
	println(names[0], names[1], names[2])

	x := []int{1, 2, 3}
	n := copy(x, []int{9, 8})
	println(n)
	show("x", x)
	x = append(x, x...)
	show("x", x)
	x = append(x[:1], x[2:]...)
	show("x", x)
	x = slices.Delete(x, 1, 3)
	show("x", x)
	x = slices.Insert(x, 1, 5, 6)
	show("x", x)

	loop := []int{1, 2, 3}
	for _, v := range loop {
		loop = append(loop, v*10)
	}
	show("loop", loop)
	for i := range loop {
		loop = append(loop, i)
	}
	println(len(loop))

	var out [][]int
	row := []int{}
	for i := range 3 {
		row = append(row, i)
		out = append(out, row)
	}
	println(len(out[0]), len(out[1]), len(out[2]))
	x[0], x[1] = x[1], x[0]
	show("swap", x)
	slices.Reverse(x)
	show("rev", x)
	bs := []byte("héy")
	println(len(bs), bs[1], string(bs))
	bs = append(bs, "!"...)
	println(string(bs))
	rs := []rune("a😀b")
	println(len(rs), string(rs[1]))
}
