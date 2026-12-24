package main

type P struct{ N int }

func get(m map[string]int, k string) int { return m[k] }

func main() {
	existingVars()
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

type found struct {
	n  int
	ok bool
}

// existingVars looks up keys using variables that already exist.
func existingVars() {
	m := map[string]int{"zero": 0, "one": 1}
	var none map[string]int
	n, ok := 7, false
	n, ok = m["zero"]
	println(n, ok)
	n, ok = m["missing"]
	println(n, ok)
	n, ok = none["one"]
	println(n, ok)
	var f found
	f.n, f.ok = m["one"]
	println(f.n, f.ok)
	keys := []string{"missing", "one"}
	for i := range keys {
		if n, ok = m[keys[i]]; ok {
			println(keys[i], n)
		} else if n, ok = m["zero"]; ok {
			println("zero", n)
		}
	}
	structs := map[string]found{"a": {n: 4}}
	f, ok = structs["a"]
	f.n++
	println(f.n, structs["a"].n, ok)
	f, ok = structs["b"]
	println(f.n, ok)
	pointers := map[string]*found{"nil": nil}
	var p *found
	p, ok = pointers["nil"]
	println(p == nil, ok)
	p, ok = pointers["b"]
	println(p == nil, ok)
	println(result(m, "one"))
}

func result(m map[string]int, key string) (n int, ok bool) {
	n, ok = m[key]
	return n, ok
}
