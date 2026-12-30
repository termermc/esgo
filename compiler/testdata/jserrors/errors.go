//go:build js

// Package jserrors holds maps that cannot be passed to JavaScript.
package jserrors

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

type headers map[string]string

func Maps(v js.Value, m map[string]any, h headers, list []map[string]int) {
	v.Invoke(m)                                                      // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.Invoke(map[string]any{"a": 1})                                 // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.Call("f", 1, h)                                                // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.New(list)                                                      // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.Set("x", []any{1, m})                                          // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.SetIndex(0, m)                                                 // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	js.ValueOf(m)                                                    // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.Invoke(meta.Object(map[string]any{"m": m}))                    // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	v.Invoke(meta.Object(map[string]headers{"m": h}))                // want "meta.Object does not convert maps inside a map; use a map[string]any with meta.Object or meta.JSMap for each value"
	js.FuncOf(func(this js.Value, args []js.Value) any { return m }) // want "a Go map cannot be passed to JavaScript directly; use meta.Object for an object, or meta.JSMap for a Map"
	meta.OmitZero(1.5)                                               // want "meta.OmitZero does not support type float64"
	meta.OmitZero(m)                                                 // want "meta.OmitZero does not support type map[string]any"
	v.Invoke(meta.Object(m), meta.JSMap(h), meta.Object(map[string]any{"m": meta.Object(m)}))
}
