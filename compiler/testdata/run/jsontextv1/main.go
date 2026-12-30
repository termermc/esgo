// Command jsontextv1 encodes and decodes types with MarshalText using encoding/json.
package main

import (
	"encoding/json"
	"errors"
)

type Color int

var errColor = errors.New("no such color")

func (c Color) MarshalText() ([]byte, error) {
	if c > 1 {
		return nil, errColor
	}
	return []byte([]string{"red", "<green>"}[c]), nil
}

func (c *Color) UnmarshalText(text []byte) error {
	*c = 0
	if string(text) == "<green>" {
		*c = 1
	}
	return nil
}

// Key is a string, whose method is not used for the keys of maps.
type Key string

func (k Key) MarshalText() ([]byte, error)     { return []byte("key " + string(k)), nil }
func (k *Key) UnmarshalText(text []byte) error { *k = Key("read " + string(text)); return nil }

type Item struct {
	Color  Color
	Empty  Color `json:",omitempty"`
	Full   Color `json:",omitempty"`
	Key    Key   `json:",omitempty"`
	Ptr    *Color
	Colors map[Color]Key
	Keys   map[Key]int
}

func main() {
	c := Color(1)
	data, err := json.Marshal(Item{Full: 1, Ptr: &c, Colors: map[Color]Key{1: "v"}, Keys: map[Key]int{"k": 2}})
	println(string(data), err == nil)
	var item Item
	println(json.Unmarshal(data, &item) == nil)
	println(item.Color, item.Full, *item.Ptr, item.Colors[1], item.Keys["read k"], item.Key == "")
	_, err = json.Marshal(Color(2))
	println(errors.Is(err, errColor))
}
