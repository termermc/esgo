//go:build js

// Command jsargs prints how values are passed to JavaScript.
package main

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

type options map[string]string

type point struct{ X int }

func show(name string, v js.Value) {
	println(name, js.Global().Get("JSON").Call("stringify", v).String())
}

func panics(name string, f func()) {
	defer func() { println(name, recover() != nil) }()
	f()
}

func main() {
	key := "k"
	var none map[string]any
	m := map[string]any{"a": 1, "b": nil}
	show("literal", meta.Object(map[string]any{"method": "GET", "a-b": true, "in": meta.Object(map[string]any{"x": []any{1, meta.Object(map[string]int{"y": 2})}})}))
	show("computed", meta.Object(map[string]any{key: 1}))
	println("proto", js.Global().Get("Object").Call("hasOwn", meta.Object(map[string]any{"__proto__": 1}), "__proto__").Bool())
	show("variable", meta.Object(m))
	show("nil", meta.Object(none))
	show("named", meta.Object(options{"a": "x"}))
	show("structs", meta.Object(map[string]point{"p": {1}}))

	numbers := map[int]string{}
	same := meta.JSMap(numbers)
	numbers[3] = "three"
	println("map", same.InstanceOf(js.Global().Get("Map")), same.Get("size").Int())
	println("nil map", meta.JSMap(none).IsNull())

	id := js.Global().Get("Object")
	var hidden any = m
	list := []any{1, []any{hidden}}
	panics("dynamic", func() { id.Invoke(hidden) })
	panics("in a slice", func() { id.Invoke(list) })
	panics("in an object", func() { meta.Object(map[string]any{key: hidden}) })
	panics("returned", func() {
		js.Global().Get("Reflect").Call("apply", js.FuncOf(func(js.Value, []js.Value) any { return hidden }), nil, []any{})
	})
}
