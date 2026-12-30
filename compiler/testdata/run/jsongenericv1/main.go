// Command jsongenericv1 encodes and decodes generic structs with encoding/json, and with v2
// in the same program.
package main

import (
	v1 "encoding/json"
	"encoding/json/v2"
)

type User struct {
	Name string            `json:"name"`
	Tags map[string]string `json:"tags"`
}

type Page[T any] struct {
	Items []T      `json:"items"`
	First *T       `json:"first"`
	Next  *Page[T] `json:"next,omitempty"`
}

func old[T any](v T) (T, string) {
	data, err := v1.Marshal(v)
	var out T
	if err == nil {
		err = v1.Unmarshal(data, &out)
	}
	if err != nil {
		println("error")
	}
	return out, string(data)
}

func current[T any](p Page[T]) (Page[T], string) {
	data, err := json.Marshal(p)
	var out Page[T]
	if err == nil {
		err = json.Unmarshal(data, &out)
	}
	if err != nil {
		println("error")
	}
	return out, string(data)
}

func main() {
	user := User{Name: "<a>"}
	p := Page[User]{Items: []User{user}, First: &user, Next: &Page[User]{Items: []User{}}}
	q, text := old(p)
	println(text, q.Items[0].Name, q.First.Name, len(q.Next.Items))
	q, text = current(p)
	println(text, q.Items[0].Name, q.First.Name, len(q.Next.Items))
	r, text := old(Page[[2]int]{Items: [][2]int{{1, 2}}})
	println(text, r.Items[0][1], r.First == nil)
}
