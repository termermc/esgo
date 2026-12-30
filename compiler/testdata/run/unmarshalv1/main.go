// Command unmarshalv1 decodes JSON into types of all kinds.
package main

import (
	"encoding/json"
	"errors"
)

type ID int

type Names []string

type Point struct{ X, Y int }

// Shared is never copied.
//
//js:ref
type Shared struct{ N, M int }

type Item struct {
	Name   string `json:"a-name"`
	At     Point
	Next   *Item
	Tags   []string
	List   []*Item
	Grid   [][]int
	Count  *int
	Counts map[string]int
	ByID   map[ID]Point
	Pair   [2]int
	Points [2]Point
	Shared Shared
	Inner  struct {
		A int
		B *Point
	}
	Ptrs []*int
	Deep map[string]map[string][]Point
}

func ok(err error) bool { return err == nil }

func decode[T any](text string) (T, error) {
	var v T
	err := json.Unmarshal([]byte(text), &v)
	return v, err
}

// early returns the value from several places, without copying it.
func early[T any](text string, n int) (T, error) {
	var v T
	if n == 0 {
		return v, errors.New("early")
	}
	for i := range n {
		if err := json.Unmarshal([]byte(text), &v); err != nil {
			return v, err
		}
		if i == 1 {
			return (v), nil
		}
	}
	return v, nil
}

func decodeInto[T any](text string, v *T) error { return json.Unmarshal([]byte(text), v) }

func decodeOver[T any](text string, v T) (T, error) {
	err := json.Unmarshal([]byte(text), &v)
	return v, err
}

func decodeList[T any](text string) ([]T, map[string][]T, *T, error) {
	var list []T
	var m map[string][]T
	var p *T
	err := errors.Join(json.Unmarshal([]byte(text), &list), json.Unmarshal([]byte(`{"k":`+text+`}`), &m))
	if len(list) > 0 {
		p = &list[0]
	}
	return list, m, p, err
}

type lists[T any] struct{ V map[string][]T }

func decodeField[T any](text string) (int, error) {
	var b lists[T]
	err := json.Unmarshal([]byte(text), &b.V)
	return len(b.V), err
}

func changesParam(p Point, a [2]int, list []string) (Point, [2]int, []string) {
	println(ok(json.Unmarshal([]byte(`{"X":100}`), &p)), ok(json.Unmarshal([]byte(`[100]`), &a)), ok(json.Unmarshal([]byte(`["changed"]`), &list)))
	return p, a, list
}

func named(text string) (list []int, err error) {
	err = json.Unmarshal([]byte(text), &list)
	return
}

var global []int
var globalPoint Point

func values() {
	var s string
	var n int
	var f float64
	var b bool
	var id ID
	println(ok(json.Unmarshal([]byte(`"text"`), &s)), ok(json.Unmarshal([]byte(`3`), &n)), ok(json.Unmarshal([]byte(`1.5`), &f)), ok(json.Unmarshal([]byte(`true`), &b)), ok(json.Unmarshal([]byte(`7`), &id)))
	println(s, n, f, b, id)
	println(ok(json.Unmarshal([]byte(`null`), &s)), s, ok(json.Unmarshal([]byte(`nul`), &s)), s)

	var names Names
	var points []Point
	var ptrs []*Point
	var grid [][]int
	println(ok(json.Unmarshal([]byte(`["a","b"]`), &names)), len(names), names[1])
	println(ok(json.Unmarshal([]byte(`[{"X":1},null,{"Y":2}]`), &points)), len(points), points[0].X, points[1].X, points[2].Y)
	println(ok(json.Unmarshal([]byte(`[{"X":1},null]`), &ptrs)), len(ptrs), ptrs[0].X, ptrs[1] == nil)
	println(ok(json.Unmarshal([]byte(`[[1,2],null,[]]`), &grid)), len(grid), len(grid[0]), len(grid[1]), len(grid[2]))
	names = append(names, "c")
	println(ok(json.Unmarshal([]byte(`null`), &names)), len(names), ok(json.Unmarshal([]byte(`[]`), &points)), len(points))

	var p *Point
	var pn *int
	println(ok(json.Unmarshal([]byte(`{"X":4}`), &p)), p.X)
	old := p
	println(ok(json.Unmarshal([]byte(`{"Y":5}`), &p)), p.X, p.Y, old == p)
	println(ok(json.Unmarshal([]byte(`null`), &p)), p == nil, old.Y)
	println(ok(json.Unmarshal([]byte(`6`), &pn)), *pn)
	println(ok(json.Unmarshal([]byte(`null`), &pn)), pn == nil)

	m := map[string]int{"a": 1, "b": 2}
	same := m
	println(ok(json.Unmarshal([]byte(`{"b":3,"__proto__":4}`), &m)), len(m), m["a"], m["b"], m["__proto__"], len(same))
	var byID map[ID]*Point
	println(ok(json.Unmarshal([]byte(`{"3":{"X":1},"-4":null}`), &byID)), len(byID), byID[3].X, byID[-4] == nil)
	println(ok(json.Unmarshal([]byte(`null`), &byID)), byID == nil)

	arr := [3]int{7, 8, 9}
	at := &arr
	println(ok(json.Unmarshal([]byte(`[1,2]`), &arr)), arr[0], arr[1], arr[2], at[0])
	println(ok(json.Unmarshal([]byte(`[4,5,6,7]`), at)), arr[0], arr[2], ok(json.Unmarshal([]byte(`null`), &arr)), arr[0])

	var anon struct {
		A int
		L []struct{ B string }
	}
	println(ok(json.Unmarshal([]byte(`{"A":1,"L":[{"B":"x"},{}]}`), &anon)), anon.A, len(anon.L), anon.L[0].B, anon.L[1].B == "")
}

func structs() {
	text := `{"a-name":"n","At":{"X":1},"Next":{"a-name":"next"},"Tags":["t"],"List":[null,{"a-name":"l"}],"Grid":[null,[1]],
		"Count":0,"Counts":{"c":1},"ByID":{"2":{"Y":3}},"Pair":[1],"Points":[null,{"X":5}],"Shared":{"N":1},
		"Inner":{"A":1,"B":{"X":2}},"Ptrs":[1,null],"Deep":{"a":{"b":[{"X":9}],"c":null}}}`
	var i Item
	println(ok(json.Unmarshal([]byte(text), &i)))
	println(i.Name, i.At.X, i.Next.Name, i.Tags[0], len(i.List), i.List[0] == nil, i.List[1].Name, len(i.Grid[0]), i.Grid[1][0])
	println(*i.Count, i.Counts["c"], i.ByID[2].Y, i.Pair[0], i.Pair[1], i.Points[0].X, i.Points[1].X, i.Shared.N)
	println(i.Inner.A, i.Inner.B.X, *i.Ptrs[0], i.Ptrs[1] == nil, i.Deep["a"]["b"][0].X, len(i.Deep["a"]["c"]))

	// What is there already is merged, unless it is null.
	next, at := i.Next, &i.At
	println(ok(json.Unmarshal([]byte(`{"At":{"Y":2},"Next":{"Tags":["x"]},"Counts":{"d":2},"Inner":{"B":{"Y":3}},"Pair":[5,6],"Tags":["1","2"]}`), &i)))
	println(i.At.X, i.At.Y, at.Y, i.Next.Name, len(next.Tags), len(i.Counts), i.Inner.A, i.Inner.B.X, i.Inner.B.Y, i.Pair[1], len(i.Tags))
	println(ok(json.Unmarshal([]byte(`{"a-name":null,"At":null,"Next":null,"Tags":null,"Count":null,"Counts":null,"Pair":null}`), &i)))
	println(i.Name, i.At.X, i.Next == nil, len(i.Tags), i.Count == nil, i.Counts == nil, i.Pair[1], len(i.List))
	println(ok(json.Unmarshal([]byte(`null`), &i)), i.Name)

	// Copies are independent.
	a := Item{Name: "a", At: Point{1, 2}}
	b := a
	println(ok(json.Unmarshal([]byte(`{"a-name":"b","At":{"X":3}}`), &b)), a.Name, a.At.X, b.Name, b.At.X, b.At.Y)
	p, arr, list := Point{1, 2}, [2]int{1, 2}, []string{"old"}
	p2, arr2, list2 := changesParam(p, arr, list)
	println(p.X, arr[0], p2.X, p2.Y, arr2[0], arr2[1], list2[0])
	arr3 := arr
	println(ok(json.Unmarshal([]byte(`[8]`), &arr3)), arr[0], arr3[0])
	kept, _ := decodeOver(`["new"]`, list)
	n, err := decodeOver(`null`, 5)
	println(kept[0], n, err == nil)
}

func targets() {
	i := &Item{Tags: []string{"a"}}
	items := []Item{{}, {}}
	n := 0
	next := func() *Item { n++; return i }
	println(ok(json.Unmarshal([]byte(`["b","c"]`), &i.Tags)), len(i.Tags), ok(json.Unmarshal([]byte(`3`), &i.Pair[1])), i.Pair[1])
	println(ok(json.Unmarshal([]byte(`["b","c"]`), &items[1].Tags)), len(items[1].Tags), len(items[0].Tags))
	println(ok(json.Unmarshal([]byte(`["d"]`), &next().Tags)), len(i.Tags), n)
	println(ok(json.Unmarshal([]byte(`{"X":3}`), &next().At)), i.At.X, n)
	list := &i.Tags
	println(ok(json.Unmarshal([]byte(`["e","f","g"]`), list)), len(i.Tags))
	println(ok(json.Unmarshal([]byte(`["h"]`), &*list)), len(i.Tags))
	println(ok(json.Unmarshal([]byte(`[1,2]`), &global)), len(global), ok(json.Unmarshal([]byte(`{"Y":2}`), &globalPoint)), globalPoint.Y)
	made := new([]int)
	println(ok(json.Unmarshal([]byte(`[1,2,3]`), made)), len(*made))
	var funcs []func() int
	for _, text := range []string{`[1]`, `[1,2]`} {
		var each []int
		json.Unmarshal([]byte(text), &each)
		funcs = append(funcs, func() int { return len(each) })
	}
	println(funcs[0](), funcs[1]())
	res, err := named(`[1,2]`)
	println(len(res), err == nil)
	_, err = named(`[1,`)
	println(err != nil)
}

func generic() {
	s, err := decode[string](`"s"`)
	println(s, err == nil)
	list, err := decode[[]Point](`[{"X":1}]`)
	println(len(list), list[0].X, err == nil)
	p, err := decode[Point](`{"X":2}`)
	println(p.X, err == nil)
	pp, err := decode[*Point](`{"X":3}`)
	println(pp.X, err == nil)
	pp, err = decode[*Point](`null`)
	println(pp == nil, err == nil)
	m, err := decode[map[string][]int](`{"a":[1,2]}`)
	println(len(m["a"]), err == nil)
	anon, err := decode[struct{ A, B int }](`{"B":4}`)
	println(anon.B, err == nil)
	_, err = decode[struct{}](`{}`)
	println(err == nil)
	zero, err := decode[int](`{`)
	println(zero, err != nil)

	for n := range 4 {
		p, err := early[Point](`{"X":2}`, n)
		a, _ := early[[2]int](`[3]`, n)
		p.Y++
		a[1]++
		println(p.X, p.Y, a[0], a[1], err == nil)
	}
	_, err = early[Point](`{`, 1)
	println(err != nil)

	n, l, pt := 1, []string{"a"}, Point{1, 2}
	println(ok(decodeInto(`5`, &n)), n, ok(decodeInto(`["b","c"]`, &l)), len(l), ok(decodeInto(`{"Y":9}`, &pt)), pt.X, pt.Y)
	ints, byKey, first, err := decodeList[int](`[4,5]`)
	println(len(ints), len(byKey["k"]), *first, err == nil)
	points, _, firstPoint, err := decodeList[Point](`[{"X":4},null]`)
	println(len(points), firstPoint.X, points[1].X, err == nil)
	fields, err := decodeField[Point](`{"a":[{"X":1}],"b":null}`)
	println(fields, err == nil)
}

func roundTrip() {
	n := 4
	in := []Item{{Name: "a", Tags: []string{"x"}, Count: &n, ByID: map[ID]Point{5: {1, 2}}, Ptrs: []*int{&n, nil}}, {}}
	data, err := json.Marshal(in)
	println(err == nil)
	var out []Item
	println(ok(json.Unmarshal(data, &out)), len(out), out[0].Name, *out[0].Count, out[0].ByID[5].Y, *out[0].Ptrs[0], out[0].Ptrs[1] == nil, out[1].Counts == nil)
}

func main() {
	values()
	structs()
	targets()
	generic()
	roundTrip()
}
