package main

type Item struct{ Name string }

func (i *Item) String() string { return i.Name }

type S interface{ String() string }

var (
	a       = b + 1
	b       = f()
	x, y    = two()
	table   = map[string]S{"one": &Item{"one"}}
	list    []string
	_         = side("blank")
	dflt    S = &Item{"default"}
	counter int
)

func side(s string) int { println("side", s); return 0 }
func f() int            { return 10 }
func two() (int, int)   { return 1, 2 }

func init() {
	list = append(list, "init1")
	n := 5
	counter += n
}

func init() {
	n := 6
	if n > 100 {
		return
	}
	list = append(list, "init2")
	counter += n
}

func main() {
	println(a, b, x, y, table["one"].String(), len(list), list[1], counter, dflt.String())
}
