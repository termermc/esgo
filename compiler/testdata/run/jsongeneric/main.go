// Command jsongeneric encodes and decodes generic structs.
package main

import (
	"encoding/json/v2"
	"time"

	"pkg.termer.net/esgo/compiler/testdata/run/jsongeneric/shape"
)

type User struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

// Page is like the result of a query.
type Page[T any] struct {
	Items []T `json:"items"`
	Total int `json:"total"`
}

type Pair[A, B any] struct {
	A     A            `json:"a"`
	B     B            `json:"b"`
	ByKey map[string]B `json:"byKey"`
	Two   [2]A         `json:"two"`
}

type Node[T any] struct {
	Value T          `json:"value"`
	Next  *Node[T]   `json:"next,omitempty"`
	Kids  []*Node[T] `json:"kids,omitempty"`
}

// Phantom does not use its type argument.
type Phantom[T any] struct{ N int }

// Wrap has other generic structs, one of them with a type argument of its own.
type Wrap[T any] struct {
	Page  Page[T]           `json:"page"`
	Lists Page[[]T]         `json:"lists"`
	Fixed shape.Slot[User]  `json:"fixed"`
	Slot  *shape.Slot[T]    `json:"slot"`
	Ghost Phantom[T]        `json:"ghost"`
	Inner struct{ X, Y *T } `json:"inner"`
}

type List[T any] []T

type Optional[T any] struct {
	V T `json:"v,omitempty"`
}

// Shared is never copied.
//
//js:ref
type Shared struct{ N int }

type Tree struct {
	Name string     `json:"name"`
	Kids Page[Tree] `json:"kids"`
}

func ok(err error) bool { return err == nil }

func show[T any](v T) {
	data, err := json.Marshal(v)
	println(string(data), ok(err))
}

func decode[T any](text string) T {
	var v T
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		println("error")
	}
	return v
}

// page only knows the type argument of the struct as its own.
func page[T any](text string) Page[T] {
	var p Page[T]
	println(ok(json.Unmarshal([]byte(text), &p)))
	return p
}

func again[T any](v T) T {
	data, _ := json.Marshal(v)
	println(string(data))
	return decode[T](string(data))
}

func wrapped[T any](v T) (string, struct{ X []T }) {
	data, _ := json.Marshal(struct{ X []T }{[]T{v}})
	var out struct{ X []T }
	_ = json.Unmarshal(data, &out)
	return string(data), out
}

func pages() {
	users := page[User](`{"items":[{"name":"Ann","age":3},{"name":"Bob"},{}],"total":3}`)
	println(len(users.Items), users.Total, users.Items[0].Name, users.Items[1].Age, users.Items[2].Name == "")
	users.Items[2].Name = "Cat"
	show(users)
	data, _ := json.Marshal(users)
	println(string(data))

	var names Page[string]
	println(ok(json.Unmarshal([]byte(`{"items":["a","b"]}`), &names)), len(names.Items), names.Items[1])
	println(ok(json.Unmarshal([]byte(`{"total":4}`), &names)), len(names.Items), names.Total)
	println(ok(json.Unmarshal([]byte(`{"items":null}`), &names)), len(names.Items), names.Total)
	show(names)
	println(len(page[*User](`{"items":[null,{"name":"x"}]}`).Items))
	show(page[*User](`{"items":[null,{"name":"x"}]}`))
	show(page[Page[time.Time]](`{"items":[{"items":["2024-05-06T07:08:09.123Z"]},{}]}`))
	show(decode[List[Page[int]]](`[{"items":[1,2]},{"total":1}]`))
	show(decode[map[string]Page[bool]](`{"a":{"items":[true,false]}}`))
	show(Page[float64]{Items: []float64{0.5}})
}

func pairs() {
	p := Pair[int, User]{A: 1, B: User{"old", 9}, ByKey: map[string]User{"x": {"X", 1}}, Two: [2]int{1, 2}}
	show(p)
	println(ok(json.Unmarshal([]byte(`{"b":{"name":"new"},"byKey":{"y":{"age":5}}}`), &p)))
	println(p.A, p.B.Name, p.B.Age, len(p.ByKey), p.ByKey["y"].Age, p.Two[1])
	var q Pair[*int, []string]
	show(q)
	println(ok(json.Unmarshal([]byte(`{"a":5,"b":["s"],"two":[1,null]}`), &q)))
	println(*q.A, q.B[0], *q.Two[0], q.Two[1] == nil)
	// Without the names, nothing changes.
	println(ok(json.Unmarshal([]byte(`{}`), &q)), *q.A, len(q.B))
	println(ok(json.Unmarshal([]byte(`{"a":null,"b":null}`), &q)), q.A == nil, len(q.B))
	show(again(Pair[User, map[string]int]{A: User{"a", 1}, B: map[string]int{"n": 2}}))
}

func nested() {
	n := decode[Node[User]](`{"value":{"name":"a"},"next":{"value":{"age":2}},"kids":[{"value":{"name":"k"}},null]}`)
	println(n.Value.Name, n.Next.Value.Age, n.Next.Next == nil, n.Kids[0].Value.Name, n.Kids[1] == nil)
	show(n)
	show(Node[int]{Value: 1, Next: &Node[int]{Value: 2}})

	w := decode[Wrap[string]](`{"page":{"items":["p"]},"lists":{"items":[["q","r"],[]]},"fixed":{"value":{"name":"f"},"last":{"age":1}},"slot":{"value":"s","last":"t"},"ghost":{"N":3},"inner":{"X":"x"}}`)
	println(w.Page.Items[0], w.Lists.Items[0][1], w.Fixed.Value.Name, w.Fixed.Last.Age, w.Slot.Value, *w.Slot.Last, w.Ghost.N, *w.Inner.X, w.Inner.Y == nil)
	show(w)
	user := User{"u", 7}
	show(again(Wrap[User]{Slot: &shape.Slot[User]{Value: user, Last: &user}}))

	v := decode[shape.Vertex[float64, User]](`{"data":{"name":"v"},"edges":[{"weight":0.5,"to":{"data":{"name":"end"}}},{"weight":1}]}`)
	println(v.Edges[0].To.Data.Name, v.Edges[1].Weight == 1, v.Edges[1].To == nil)
	show(v)

	t := decode[Tree](`{"name":"root","kids":{"items":[{"name":"leaf"}],"total":1}}`)
	println(t.Kids.Items[0].Name, len(t.Kids.Items[0].Kids.Items))
	show(t)
}

func optional() {
	show(Optional[string]{})
	show(Optional[string]{"x"})
	show(Optional[int]{})
	show(Optional[[]int]{})
	show(Optional[*User]{})
	show(Optional[*User]{&User{}})
	show(Optional[map[string]int]{})
	show(Optional[Optional[string]]{})
}

func main() {
	pages()
	pairs()
	nested()
	optional()
	text, out := wrapped(User{"w", 1})
	println(text, out.X[0].Name)
	text, nums := wrapped(5)
	println(text, nums.X[0])

	shared := &Shared{1}
	a := shape.Slot[Shared]{Value: *shared}
	println(ok(json.Unmarshal([]byte(`{"value":{"N":2}}`), &a)), a.Value.N, shared.N)
}
