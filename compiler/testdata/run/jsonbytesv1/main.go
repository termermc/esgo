// Command jsonbytesv1 encodes and decodes bytes using encoding/json.
package main

import "encoding/json"

type Level byte

// Named has a method, so a slice of it is a list.
type Named byte

func (n Named) MarshalText() ([]byte, error) { return []byte{'a' + byte(n)}, nil }

type Item struct {
	Data   []byte
	Fixed  [2]byte
	Levels []Level
	Named  []Named
	Omit   []byte `json:",omitempty"`
}

func main() {
	data, err := json.Marshal(Item{Data: []byte("<é>"), Fixed: [2]byte{1, 2}, Levels: []Level{1, 2}, Named: []Named{0, 1}})
	println(string(data), err == nil)
	var item struct {
		Data   []byte
		Fixed  [2]byte
		Levels []Level
	}
	println(json.Unmarshal(data, &item) == nil, string(item.Data), item.Fixed[1], item.Levels[1])
	println(json.Unmarshal([]byte(`{"Data":null}`), &item) == nil, len(item.Data))
}
