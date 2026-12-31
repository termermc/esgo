// Command jsonmethodsv1 encodes and decodes types with JSON methods using encoding/json.
package main

import "encoding/json"

type Color int

func (c Color) MarshalJSON() ([]byte, error) { return json.Marshal([]string{"<red>", "green"}[c]) }

func (c *Color) UnmarshalJSON(data []byte) error {
	var name string
	err := json.Unmarshal(data, &name)
	*c = 0
	if name == "green" {
		*c = 1
	}
	return err
}

// Key has methods for JSON and for text. Maps use the ones for text.
type Key int

func (Key) MarshalJSON() ([]byte, error)       { return []byte(`"json"`), nil }
func (Key) MarshalText() ([]byte, error)       { return []byte("text"), nil }
func (k *Key) UnmarshalJSON(data []byte) error { *k = 1; return nil }
func (k *Key) UnmarshalText(text []byte) error { *k = 2; return nil }

type Item struct {
	Color  Color
	Empty  Color `json:",omitempty"`
	Full   Color `json:",omitempty"`
	Colors []Color
	Key    Key
	Keys   map[Key]Color
	Plain  map[Color]int
}

func main() {
	data, err := json.Marshal(Item{Full: 1, Colors: []Color{1, 0}, Keys: map[Key]Color{0: 1}, Plain: map[Color]int{1: 5}})
	println(string(data), err == nil)
	var item Item
	println(json.Unmarshal(data, &item) == nil, item.Color, item.Full, item.Colors[0], item.Key, item.Keys[2], item.Plain[1])
}
