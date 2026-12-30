// Command jsonbothv1 uses both versions of JSON for the same types.
package main

import (
	v1 "encoding/json"
	"encoding/json/v2"
)

type Item struct {
	Name  string            `json:"name"`
	Count int               `json:"count,omitempty"`
	Tags  map[string]string `json:"tags"`
	Next  *Item             `json:"next,omitempty"`
}

func old[T any](x T) (string, T) {
	data, err := v1.Marshal(x)
	var back T
	if err == nil {
		err = v1.Unmarshal(data, &back)
	}
	if err != nil {
		println(err.Error())
	}
	return string(data), back
}

func current[T any](x T) (string, T) {
	data, err := json.Marshal(x)
	var back T
	if err == nil {
		err = json.Unmarshal(data, &back)
	}
	if err != nil {
		println(err.Error())
	}
	return string(data), back
}

func main() {
	x := Item{Name: "<a>", Next: &Item{Name: "b", Count: 2, Tags: map[string]string{"k": "&"}}}
	a, _ := v1.Marshal(x)
	b, _ := json.Marshal(x)
	println(string(a))
	println(string(b))
	text, back := old([]Item{x})
	println(text, back[0].Name, back[0].Next.Count, back[0].Next.Tags["k"])
	text, back = current([]Item{x})
	println(text, back[0].Name, back[0].Next.Count, back[0].Next.Tags["k"])
}
