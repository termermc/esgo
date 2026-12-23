package main

type Kind string

const (
	A Kind = "a"
	B Kind = "b"
)

type P struct{ X int }

func f(k Kind, n int) string {
	for {
		switch k {
		case A:
			if n > 0 {
				break
			}
			return "a0"
		case B:
			x := n * 2
			if x > 2 {
				return "b big"
			}
			return "b"
		default:
			return "?"
		}
		n--
	}
}

func g(v any) string {
	switch v {
	case "s":
		return "s"
	case nil:
		return "nil"
	}
	switch s, ok := v.(string); {
	case ok && s == "t":
		return "t"
	case ok:
		return "string"
	}
	return "none"
}

func h(p P) string {
	switch p {
	case P{1}:
		return "one"
	case P{2}:
		return "two"
	}
	return "many"
}

func main() {
	println(f(A, 2), f(B, 1), f(B, 2), f("z", 0))
	println(g("s"), g(nil), g("t"), g("u"), g(1))
	println(h(P{1}), h(P{2}), h(P{3}))
	x := 3
	switch y := x; {
	case y > 2:
		x := "shadow"
		println(x)
	}
	switch x := any(x).(type) {
	case string:
		println("s", x)
	default:
		println("d")
	}
}
