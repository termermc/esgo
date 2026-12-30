//go:build js

// Command omitzero prints objects made with meta.OmitZero, in functions that are inlined
// if their argument is a literal.
package main

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

type kind string

const (
	none kind = ""
	some kind = "some"
)

type wrapped js.Value

type options struct {
	Kind  kind
	On    bool
	Count int
}

type request struct {
	Name    string
	Value   js.Value
	Options options
}

func show(what, name string, v js.Value) {
	println(what, name, js.Global().Get("Object").Call("keys", v).Call("join").String(), js.Global().Get("JSON").Call("stringify", v).String())
}

//js:inline
func do(what string, r *request) {
	show(what, r.Name, meta.Object(map[string]any{
		"value": meta.OmitZero(r.Value),
		"kind":  meta.OmitZero(r.Options.Kind),
		"on":    meta.OmitZero(r.Options.On),
		"count": meta.OmitZero(r.Options.Count),
	}))
}

//js:inline
func object(m map[string]any) js.Value { return meta.Object(m) }

//js:inline
func optional(m map[string]string) js.Value {
	return meta.Object(map[string]any{"m": meta.OmitZero(m)})
}

// swapped reads the fields in another order than a literal evaluates them.
//
//js:inline
func swapped(o options) js.Value {
	return meta.Object(map[string]any{"count": o.Count, "kind": string(o.Kind)})
}

// twice reads a field more than once.
//
//js:inline
func twice(o *options) int { return o.Count + o.Count }

var calls int

func next() int { calls++; return calls }

func nextKind() kind { calls++; return kind(js.ValueOf(calls).Call("toString").String()) }

func main() {
	do("empty", &request{})
	do("literal", &request{Name: "a", Value: js.ValueOf(""), Options: options{Kind: some, On: true, Count: 2}})
	do("zero constant", &request{Name: "b", Options: options{Kind: none, Count: 0}})
	do("null", &request{Value: js.Null()})
	k, n := some, 0
	do("variables", &request{Options: options{Kind: k, Count: n}})
	o := options{Count: 3}
	do("struct variable", &request{Name: "c", Options: o})
	r := &request{Name: "d", Options: o}
	do("pointer", r)
	do("call", &request{Options: options{Count: next()}})

	show("order", "", swapped(options{Kind: nextKind(), Count: next()}))
	x := 1
	change := func() kind { x = 5; return "changed" }
	show("changed before", "", swapped(options{Kind: change(), Count: x}))
	println("twice", twice(&options{Count: next()}), twice(&options{Count: 4}), twice(&options{Kind: nextKind(), Count: 4}), calls)
	show("undefined stays", "", meta.Object(map[string]any{"a": js.Undefined(), "b": meta.OmitZero(false)}))
	key := "k"
	m := map[string]string{"a": "b"}
	var null map[string]string
	show("object", "", object(map[string]any{"a": 1, "b-c": next(), string(some): nil}))
	show("empty object", "", object(map[string]any{}))
	show("nil object", "", object(nil))
	show("computed key", "", object(map[string]any{key: 1}))
	println("proto", js.Global().Get("Object").Call("hasOwn", object(map[string]any{"__proto__": 1}), "__proto__").Bool())
	show("map", "", optional(map[string]string{"a": "b"}))
	show("no map", "", optional(nil))
	show("empty map", "", optional(map[string]string{}))
	show("map variable", "", optional(m))
	show("nil variable", "", optional(null))
	show("map with key", "", optional(map[string]string{key: "b"}))
	println("zero value", js.Value(wrapped{}).IsUndefined(), js.Value{}.IsUndefined())
	println("alone", meta.OmitZero("").IsUndefined(), meta.OmitZero("a").String())
}
