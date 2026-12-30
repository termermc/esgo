// Command jsontext encodes and decodes types with methods such as MarshalText.
package main

import (
	"encoding/json/v2"
	"errors"
	"strings"

	"pkg.termer.net/esgo/compiler/testdata/run/jsontext/id"
)

type Color int

const (
	Red Color = iota
	Green
)

var colors = []string{"red", "green"}

var errColor = errors.New("no such color")

func (c Color) String() string { return colors[c] }

func (c Color) MarshalText() ([]byte, error) {
	if int(c) >= len(colors) {
		return nil, errColor
	}
	return []byte(c.String()), nil
}

func (c *Color) UnmarshalText(text []byte) error {
	for i, name := range colors {
		if name == string(text) {
			*c = Color(i)
			return nil
		}
	}
	return errColor
}

// Name is a struct that is one string in JSON.
type Name struct {
	First, Last string
	reads       int
}

func (n *Name) MarshalText() ([]byte, error) { return []byte(n.First + " " + n.Last), nil }

func (n *Name) UnmarshalText(text []byte) error {
	n.First, n.Last, _ = strings.Cut(string(text), " ")
	n.reads++
	return nil
}

// Tags is a map, so its method does not need a pointer.
type Tags map[string]bool

func (t Tags) UnmarshalText(text []byte) error {
	for tag := range strings.SplitSeq(string(text), ",") {
		t[tag] = true
	}
	return nil
}

// Lower only encodes.
type Lower string

func (l Lower) MarshalText() ([]byte, error) { return []byte(strings.ToLower(string(l))), nil }

// Odd has a method with another signature, which does not count.
type Odd int

func (Odd) MarshalText() string { return "odd" }

// Range has a type parameter.
type Range[T any] struct{ From, To T }

func (r Range[T]) MarshalText() ([]byte, error) {
	var zero T
	_ = zero
	return []byte("range"), nil
}

// Shared is never copied.
//
//js:ref
type Shared struct{ Text string }

func (s Shared) MarshalText() ([]byte, error)     { return []byte(s.Text), nil }
func (s *Shared) UnmarshalText(text []byte) error { s.Text += string(text); return nil }

type Item struct {
	ID       id.ID           `json:"id"`
	Color    Color           `json:"color"`
	Maybe    *Color          `json:"maybe"`
	Name     Name            `json:"name"`
	Alias    *Name           `json:"alias"`
	Colors   []Color         `json:"colors"`
	Pair     [2]Color        `json:"pair"`
	ByColor  map[Color]int   `json:"byColor"`
	Favorite map[string]Name `json:"favorite"`
	Lower    Lower           `json:"lower"`
	Odd      Odd             `json:"odd"`
}

type Optional struct {
	Color Color  `json:"color,omitempty"`
	Zero  Color  `json:"zero,omitzero"`
	Lower Lower  `json:"lower,omitempty"`
	Name  *Name  `json:"name,omitempty"`
	Ptr   *Lower `json:"ptr,omitempty"`
}

// Embeds has the methods of Name.
type Embeds struct {
	Name
	Other int
}

func show[T any](v T) {
	data, err := json.Marshal(v)
	println(string(data), err == nil)
}

func decode[T any](text string) (T, error) {
	var v T
	err := json.Unmarshal([]byte(text), &v)
	return v, err
}

func items() {
	const text = `{"id":"0a1bff00","color":"green","maybe":"green","name":"Ann Lee","alias":"Bob May","colors":["green","red"],"pair":["red","green"],"byColor":{"green":3},"favorite":{"x":"C D"},"lower":"UP","odd":4}`
	item, err := decode[Item](text)
	println(err == nil, item.ID[1], item.Color, *item.Maybe, item.Name.Last, item.Alias.First, item.Colors[0], item.Pair[1], item.ByColor[Green], item.Favorite["x"].First, item.Lower, item.Odd)
	show(item)
	alias, name := item.Alias, item.Name
	println(json.Unmarshal([]byte(`{"color":"red","name":"New Name","alias":"Same Pointer","maybe":null}`), &item) == nil)
	println(item.Color, item.Name.First, item.Name.reads, name.First, alias.Last, alias.reads, item.Maybe == nil, item.ID[1])
	show(Item{Name: Name{First: "a"}})
	item, err = decode[Item](`{}`)
	println(err == nil, item.Name.reads, item.Color, item.Alias == nil)
}

func alone() {
	var c Color
	println(json.Unmarshal([]byte(`"green"`), &c) == nil, c)
	p := &c
	println(json.Unmarshal([]byte(`"red"`), p) == nil, c)
	var n Name
	println(json.Unmarshal([]byte(`"X Y"`), &n) == nil, n.First, n.Last)
	var i id.ID
	println(json.Unmarshal([]byte(`"01020304"`), &i) == nil, i[3])
	show(c)
	show(&n)
	show(i)
	show([]*Color{p, nil})
	show(map[Lower]Color{"K": Green})
	show(Range[int]{1, 2})
	show(Embeds{Name{First: "in", Last: "side"}, 1})
	e, err := decode[Embeds](`"out er"`)
	println(e.Last, e.Other, err == nil)
	tags := Tags{}
	println(json.Unmarshal([]byte(`"a,b"`), &tags) == nil, len(tags), tags["b"])
	colors, err := decode[map[string][]Color](`{"a":["green"]}`)
	println(colors["a"][0], err == nil)
	keys, err := decode[map[Color]Color](`{"green":"red"}`)
	println(len(keys), keys[Green], err == nil)
	s := struct{ S Shared }{Shared{"x"}}
	println(json.Unmarshal([]byte(`{"S":"y"}`), &s) == nil, strings.HasSuffix(s.S.Text, "y"))
}

func optional() {
	low := Lower("")
	show(Optional{})
	show(Optional{Color: Green, Zero: Green, Lower: "A", Name: &Name{}, Ptr: &low})
}

func failures() {
	_, err := json.Marshal([]Color{5})
	println(errors.Is(err, errColor))
	_, err = decode[Item](`{"color":"blue"}`)
	println(errors.Is(err, errColor))
	_, err = decode[[]id.ID](`["1"]`)
	println(errors.Is(err, id.ErrLength), errors.Is(err, errColor))
	_, err = decode[Item](`{`)
	println(err != nil, errors.Is(err, errColor))
}

func main() {
	items()
	alone()
	optional()
	failures()
}
