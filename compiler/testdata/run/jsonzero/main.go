// Command jsonzero leaves out zero values in JSON.
package main

import (
	"encoding/json/v2"
	"math"
	"time"
)

type Point struct{ X, Y int }

// Seven has its own idea of zero.
type Seven int

func (s Seven) IsZero() bool { return s == 7 }

type Money struct{ Cents int }

func (m *Money) IsZero() bool { return m == nil || m.Cents < 0 }

// Odd has a method with another signature, which does not count.
type Odd struct{ N int }

func (Odd) IsZero() int { return 1 }

type Text string

func (t Text) MarshalText() ([]byte, error) { return []byte("text " + string(t)), nil }

type Item struct {
	At     Point              `json:",omitzero"`
	Pair   [2]int             `json:",omitzero"`
	Points [2]Point           `json:",omitzero"`
	Bytes  [2]byte            `json:",omitzero"`
	None   [0]int             `json:",omitzero"`
	Empty  struct{}           `json:",omitzero"`
	Seven  Seven              `json:",omitzero"`
	SevenP *Seven             `json:",omitzero"`
	Money  Money              `json:",omitzero"`
	MoneyP *Money             `json:",omitzero"`
	Odd    Odd                `json:",omitzero"`
	Text   Text               `json:",omitzero"`
	Float  float64            `json:",omitzero"`
	Bool   bool               `json:",omitzero"`
	Str    string             `json:",omitzero"`
	Map    map[string]int     `json:",omitzero"`
	Ptr    *Point             `json:",omitzero"`
	When   time.Time          `json:",omitzero"`
	WhenP  *time.Time         `json:",omitzero"`
	Anon   struct{ A, b int } `json:",omitzero"`
}

type Both struct {
	N     int            `json:",omitzero,omitempty"`
	S     string         `json:",omitzero,omitempty"`
	List  []int          `json:",omitzero,omitempty"`
	Map   map[string]int `json:",omitzero,omitempty"`
	Ptr   *Point         `json:",omitzero,omitempty"`
	At    Point          `json:",omitzero,omitempty"`
	Inner struct {
		L []int `json:",omitempty"`
	} `json:",omitempty"`
}

type Holder struct {
	D struct{ In Deeper } `json:",omitzero"`
}

type Deeper struct {
	F    float64
	Pair [2]Point
	Ptr  *Point
	hide int
}

func show[T any](v T) {
	data, err := json.Marshal(v)
	println(string(data), err == nil)
}

func main() {
	show(Item{})
	nothing := 0.0
	seven := Seven(7)
	eight := Seven(8)
	var zero time.Time
	now := time.Unix(1, 0)
	show(Item{Seven: 7, SevenP: &seven, Money: Money{-1}, MoneyP: &Money{-1}, WhenP: &zero, Float: -nothing})
	show(Item{At: Point{0, 1}, Pair: [2]int{0, 2}, Points: [2]Point{{}, {1, 0}}, Bytes: [2]byte{0, 1}, SevenP: &eight, MoneyP: &Money{},
		Odd: Odd{1}, Text: "t", Float: 0.5, Bool: true, Str: "s", Map: map[string]int{}, Ptr: &Point{}, Anon: struct{ A, b int }{0, 1}})
	show(Item{When: now}.When.Unix())
	show(Both{})
	show(Both{N: 1, S: "s", List: []int{0}, Map: map[string]int{"a": 0}, Ptr: &Point{}, At: Point{1, 0}})
	h := Holder{}
	show(h)
	h.D.In.hide = 1
	show(h)
	h.D.In = Deeper{Pair: [2]Point{{}, {0, 3}}}
	show(h)
	h.D.In = Deeper{F: math.NaN()}
	show(h.D.In.F != 0)
	_, err := json.Marshal(h)
	println(err != nil)
}
