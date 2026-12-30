// Command structparts takes parts out of structs and then changes the structs.
package main

import "encoding/json/v2"

type Name struct{ First string }
type Item struct {
	Name Name
	N    int
}

func one() {
	item := Item{Name: Name{"old"}}
	name := item.Name
	item.Name.First = "x"
	println("one", name.First)
}
func onePtr() {
	item := &Item{Name: Name{"old"}}
	name := item.Name
	item.Name.First = "x"
	println("onePtr", name.First)
}
func two() {
	item := Item{Name: Name{"old"}}
	e, f := item.Name, item.N
	item.Name.First = "x"
	println("two", e.First, f)
}
func change(i *Item) { i.Name.First = "c" }
func call() {
	item := Item{Name: Name{"old"}}
	name := item.Name
	change(&item)
	println("call", name.First)
}
func js() {
	item := Item{Name: Name{"old"}}
	name := item.Name
	_ = json.Unmarshal([]byte(`{"Name":{"First":"new"}}`), &item)
	println("js", name.First)
}
func jsOnce(item *Item) {
	name := item.Name
	_ = json.Unmarshal([]byte(`{"Name":{"First":"new"}}`), item)
	println("jsOnce", name.First)
}
func whole() {
	item := Item{Name: Name{"old"}}
	name := item
	_ = json.Unmarshal([]byte(`{"Name":{"First":"new"}}`), &item)
	println("whole", name.Name.First)
}
func arr() {
	x := struct{ A [2]int }{}
	a, b := x.A, 1
	x.A[0] = 5
	println("arr", a[0], b)
}
func assign() {
	item := Item{Name: Name{"old"}}
	var a, b Name
	a, b = item.Name, item.Name
	item.Name.First = "x"
	println("assign", a.First, b.First)
}

func other() {
	item := Item{Name: Name{"old"}}
	item.N = 3
	name := item.Name // not copied
	item.N++
	println("other", name.First, item.N)
}
func replaced() {
	item := Item{Name: Name{"old"}}
	p := &item
	name := item.Name
	item = Item{Name: Name{"new"}}
	println("replaced", name.First, p.Name.First)
}
func loop() {
	list := [2]Name{{"a"}, {"b"}}
	for i, x := range list {
		list[1].First = "changed"
		list[i].First = "x"
		println("loop", x.First)
	}
	var kept []Name
	item := Item{}
	for range 2 {
		name := item.Name
		kept = append(kept, name)
		item.Name.First += "x"
	}
	println(kept[0].First, kept[1].First)
}

type Outer struct{ In *Item }

func pointer() {
	o := Outer{&Item{Name: Name{"old"}}}
	name := o.In.Name
	_ = json.Unmarshal([]byte(`{"In":{"Name":{"First":"new"}}}`), &o)
	println("pointer", name.First, o.In.Name.First)
}
func decode(item *Item) { _ = json.Unmarshal([]byte(`{"Name":{"First":"new"}}`), item) }
func param(name Name, item *Item) {
	decode(item)
	println("param", name.First)
}
func generic[T any](v *T, name Name) {
	_ = json.Unmarshal([]byte(`{"Name":{"First":"new"}}`), v)
	println("generic", name.First)
}

func main() {
	other()
	replaced()
	loop()
	pointer()
	a, b := &Item{Name: Name{"old"}}, &Item{Name: Name{"old"}}
	param(a.Name, a)
	generic(b, b.Name)
	one()
	onePtr()
	two()
	call()
	js()
	jsOnce(&Item{Name: Name{"old"}})
	whole()
	arr()
	assign()
}
