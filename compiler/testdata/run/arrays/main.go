package main

type Board struct{ Cells [3][3]int }

func set(b Board) Board {
	b.Cells[1][1] = 5
	return b
}

func first(a [3]int) int { a[0] = 99; return a[0] }

func main() {
	a := [3]int{1, 2, 3}
	b := a
	b[0] = 10
	println(a[0], b[0], len(a), first(a), a[0])
	var board Board
	c := set(board)
	println(board.Cells[1][1], c.Cells[1][1])
	pa := &a
	pa[1] = 7
	println(a[1])
	for i, v := range a {
		println(i, v)
	}
	grid := [2][2]string{{"a", "b"}, {"c", "d"}}
	other := grid
	other[0][0] = "z"
	println(grid[0][0], other[0][0])
	days := [...]string{"mon", "tue"}
	println(len(days), days[1])
	list := [][2]int{{1, 2}, {3, 4}}
	for _, p := range list {
		p[0] = 0
	}
	println(list[0][0])
}
