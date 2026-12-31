// Command jsonembedv1 encodes and decodes structs with embedded fields using encoding/json.
package main

import "encoding/json"

type Base struct {
	ID   int
	Name string `json:",omitempty"`
}

type Text string

type hidden int

type A struct{ X int }

func (A) MarshalJSON() ([]byte, error) { return []byte("1"), nil }

type B struct{ Y int }

func (B) MarshalJSON() ([]byte, error) { return []byte("2"), nil }

// Both has two methods with the same name, so encoding/json uses neither.
type Both struct {
	A
	B
}

type Item struct {
	*Base
	Text
	hidden
	Both Both
}

type private struct{ a int }

type Empty struct{ private }

func main() {
	data, err := json.Marshal(Item{Text: "t", hidden: 3})
	println(string(data), err == nil)
	var item Item
	println(json.Unmarshal([]byte(`{"ID":4,"Text":"u","Both":{"Y":6}}`), &item) == nil, item.ID, item.Text, item.Both.Y)
	data, err = json.Marshal(item)
	println(string(data), err == nil)
	data, err = json.Marshal(Empty{})
	println(string(data), err == nil)
}
