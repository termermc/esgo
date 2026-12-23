package main

import (
	"slices"

	"pkg.termer.net/esgo/examples/meta"
)

type Cart struct{ Items []string }

// out never leaves the function except by being returned, so append can push.
func squares(n int) []int {
	var out []int
	for i := range n {
		out = append(out, i*i)
	}
	return out
}

func main() {
	s := squares(4)
	println(len(s), s[3])

	// t shares s, so append must not change t.
	t := s
	s = append(s, 99)
	println(len(t), len(s))

	a := Cart{Items: []string{"tea"}}
	b := a
	b.Items = append(b.Items, "milk")
	println(len(a.Items), len(b.Items))

	var log []string
	meta.Push(&log, "start", "stop")
	println(len(log))

	// Reading a subslice is fine. Writing needs a clone.
	mid := slices.Clone(s[1:3])
	mid[0] = 42
	println(s[1], mid[0], len(s[2:]))

	s = slices.Delete(s, 0, 2)
	println(len(s), s[0])
}
