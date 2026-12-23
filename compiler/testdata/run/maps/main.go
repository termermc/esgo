package main

type P struct{ N int }

func get(m map[string]int, k string) int { return m[k] }

func main() {
	var m map[string]int
	println(m["a"], len(m), m == nil)
	if _, ok := m["x"]; !ok {
		println("missing")
	}
	for range m {
		println("never")
	}
	delete(m, "a")
	m = map[string]int{"a": 1, "b": 2}
	m["a"]++
	m["c"] += 5
	println(m["a"], m["c"], len(m), get(m, "b"), get(nil, "b"))
	v, ok := m["zz"]
	println(v, ok)
	v, ok = m["b"]
	println(v, ok)
	if v, ok := m["a"]; ok && v > 1 {
		println("a is", v)
	} else {
		println("else", v)
	}
	if v, ok := m["q"]; ok {
		println("q is", v)
	} else {
		println("else", v)
	}
	sum := 0
	for _, v := range m {
		sum += v
	}
	keys := 0
	for range m {
		keys++
	}
	println(sum, keys)
	delete(m, "a")
	println(len(m))

	ptrs := map[int]*P{1: {5}}
	println(ptrs[1].N, ptrs[2] == nil)
	ptrs[1].N++
	println(ptrs[1].N)
	if p := ptrs[3]; p == nil {
		println("nil ptr")
	}
	structs := map[string]P{"x": {1}}
	p, ok := structs["x"]
	p.N = 9
	println(structs["x"].N, p.N, ok)
	p2, ok := structs["y"]
	println(p2.N, ok)
	nested := map[string]map[string]int{}
	println(nested["a"]["b"])
	nested["a"] = map[string]int{"b": 3}
	println(nested["a"]["b"])
	lists := map[string][]int{}
	lists["a"] = append(lists["a"], 1)
	lists["a"] = append(lists["a"], 2)
	println(len(lists["a"]), len(lists["b"]))
	sets := map[string]bool{"yes": true}
	if sets["yes"] && !sets["no"] {
		println("set ok")
	}
	b := sets["no"]
	println(b)
	clear(sets)
	println(len(sets))
	same := lists
	same["z"] = nil
	println(len(lists))
	n := 0
	for k := range m {
		if k == "b" {
			continue
		}
		n++
	}
	println(n)
}
