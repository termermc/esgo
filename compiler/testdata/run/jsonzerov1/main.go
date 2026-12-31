// Command jsonzerov1 leaves out zero values using encoding/json.
package main

import "encoding/json"

type Point struct{ X, Y int }

type Money struct{ Cents int }

func (m *Money) IsZero() bool { return m.Cents < 0 }

type Item struct {
	At    Point          `json:",omitzero"`
	Empty Point          `json:",omitempty"`
	Pair  [2]int         `json:",omitzero,omitempty"`
	Money Money          `json:",omitzero"`
	N     int            `json:",omitzero,omitempty"`
	List  []int          `json:",omitzero,omitempty"`
	Map   map[string]int `json:",omitzero"`
	Maps  map[string]int `json:",omitempty"`
	Ptr   *Point         `json:",omitzero"`
}

func main() {
	for _, item := range []Item{{}, {Money: Money{-1}, Map: map[string]int{}, Maps: map[string]int{}}, {At: Point{1, 0}, Pair: [2]int{0, 1}, N: 1, List: []int{0}, Ptr: &Point{}}} {
		data, err := json.Marshal(item)
		println(string(data), err == nil)
	}
}
