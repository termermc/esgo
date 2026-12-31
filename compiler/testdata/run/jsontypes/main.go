// Command jsontypes decodes JSON whose values have the wrong types. Without checks, some of
// them would change the prototypes of JavaScript's objects.
package main

import (
	"encoding/json/v2"
	"time"
)

type Row struct{ Name string }

type Move struct {
	Row, Col, Cell int
	Name           string
}

type Odd struct {
	C string            `json:"constructor"`
	P string            `json:"__proto__"`
	S map[string]string `json:"toString"`
	V *int              `json:"valueOf"`
}

type Outer struct {
	*Inner
	N int
}

type Inner struct {
	H string `json:"hasOwnProperty"`
}

type Text string

func (t *Text) UnmarshalText(b []byte) error { *t = Text(b); return nil }

type Page[T any] struct {
	Item  T
	Items []T
}

func try[T any](texts ...string) {
	for _, text := range texts {
		var v T
		print1(text, json.Unmarshal([]byte(text), &v) == nil)
	}
}

func print1(text string, ok bool) { println(text, ok) }

func move(text string) {
	rows, grid, cube := []Row{{"a"}}, [][]string{{"a"}}, [][][]string{{{"a"}}}
	var m Move
	if json.Unmarshal([]byte(text), &m) != nil {
		println("rejected", text)
		return
	}
	rows[m.Row].Name = m.Name
	grid[m.Row][m.Col] = m.Name
	cube[m.Row][m.Col][m.Cell] = m.Name
	println("moved", rows[0].Name, grid[0][0], cube[0][0][0])
}

func main() {
	move(`{"Name":"b"}`)
	move(`{"Row":"__proto__","Name":"b"}`)
	move(`{"Row":["__proto__"],"Col":"__proto__","Cell":"admin","Name":"b"}`)
	move(`{"Row":0.5}`)

	try[int](`1`, `-1`, `"1"`, `1.5`, `true`, `{}`, `[]`, `[1]`, `null`)
	try[uint](`1`, `-1`, `"1"`, `null`)
	try[uint8](`0`, `255`, `256`, `-1`, `"1"`, `null`)
	try[int8](`127`, `-128`, `128`, `-129`)
	try[int32](`2147483647`, `2147483648`, `-2147483648`)
	try[uint32](`4294967295`, `4294967296`)
	try[float64](`1.5`, `"1.5"`, `[1]`, `null`)
	try[string](`"a"`, `1`, `["a"]`, `{"length":1}`, `false`, `null`)
	try[bool](`true`, `0`, `"true"`, `null`)
	try[time.Time](`"2026-12-31T10:00:00Z"`, `"soon"`, `5`, `null`)
	try[Text](`"a"`, `1`, `[]`)
	try[Row](`{}`, `[]`, `"Name"`, `1`, `null`, `{"Name":1}`, `{"__proto__":{"Name":1}}`)
	try[*Row](`null`, `{"Name":"a"}`, `[]`)
	try[*int](`null`, `1`, `"1"`)
	try[[]int](`[1,2]`, `[1,"2"]`, `{"length":1}`, `"ab"`, `null`, `{"__proto__":[]}`)
	try[[][]string](`[["a"]]`, `[["a",1]]`, `["a"]`)
	try[[2]int](`[1,2]`, `[1,"2"]`, `{"__proto__":{"x":1}}`, `"ab"`)
	try[[]byte](`"AQID"`, `5`, `[1]`)
	try[[3]byte](`"AQID"`, `5`, `null`)
	try[map[string]int](`{"a":1}`, `{"a":"1"}`, `[]`, `"ab"`, `null`)
	try[map[int]bool](`{"1":true,"-2":false}`, `{"a":true}`, `{"":true}`, `{"1.5":true}`, `{"0x1":true}`)
	try[map[uint8]bool](`{"255":true}`, `{"256":true}`, `{"-1":true}`)
	try[Page[int]](`{"Item":1,"Items":[2]}`, `{"Item":"1"}`, `{"Items":["2"]}`, `{"Items":2}`)
	try[Page[[]Row]](`{"Item":[{}],"Items":[[{}]]}`, `{"Item":{}}`, `{"Items":[{}]}`)

	var ints []int
	var texts []string
	println(json.Unmarshal([]byte(`[5,null,6]`), &ints) == nil, ints[0], ints[1], ints[2])
	println(json.Unmarshal([]byte(`["a",null]`), &texts) == nil, texts[0], texts[1] == "")
	n := 7
	println(json.Unmarshal([]byte(`"x"`), &n) == nil, n)

	var odd Odd
	println(json.Unmarshal([]byte(`{}`), &odd) == nil, odd.C == "", odd.P == "", odd.S == nil, odd.V == nil)
	println(json.Unmarshal([]byte(`{"constructor":"c","__proto__":"p","toString":{"a":"s"},"valueOf":4}`), &odd) == nil)
	println(odd.C, odd.P, odd.S["a"], *odd.V)
	out, err := json.Marshal(odd)
	println(string(out), err == nil)
	var outer Outer
	println(json.Unmarshal([]byte(`{"N":1}`), &outer) == nil, outer.Inner == nil, outer.N)
	println(json.Unmarshal([]byte(`{"hasOwnProperty":"h"}`), &outer) == nil, outer.H)
}
