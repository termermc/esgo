// Command jsonembed encodes and decodes structs with embedded fields.
package main

import (
	"encoding/json/v2"

	"pkg.termer.net/esgo/compiler/testdata/run/jsonembed/base"
)

type User struct {
	base.Model
	Name string `json:"name"`
}

// Hides has its own id, so not all fields of Model are used.
type Hides struct {
	ID string `json:"id"`
	base.Model
}

type Pointer struct {
	*base.Model
	N int
}

// PointerHides needs a new Model for only one of its fields.
type PointerHides struct {
	*base.Model
	ID int `json:"id"`
}

type inner struct {
	A int
	b int
}

type Lower struct {
	inner
	C int
}

type Named struct {
	base.Model `json:"model"`
	inner      `json:"inner"`
	Text       `json:"text"`
}

type Text string

type Left struct{ X, Same int }
type Right struct{ Y, Same int }
type Tagged struct {
	Same int `json:"Same"`
}

// Both has neither Same.
type Both struct {
	Left
	Right
}

// Wins has the one with a tag.
type Wins struct {
	Left
	Tagged
}

type Nested struct {
	*User
	Both
	Extra bool
}

type List struct {
	base.Page[User]
	Total int
}

type Recursive struct {
	*Recursive
	N int
}

type Option struct {
	Model base.Model      `json:",embed"`
	Anon  struct{ Q int } `json:",embed"`
	Ptr   *Left           `json:",embed"`
}

// Account uses its own fields and one more.
type Account struct {
	Name   string `json:"name"`
	Secret string `json:"-"`
}

func (a Account) MarshalJSON() ([]byte, error) {
	type plain Account
	return json.Marshal(struct {
		plain
		HasSecret bool `json:"hasSecret"`
	}{plain(a), a.Secret != ""})
}

func (a *Account) UnmarshalJSON(data []byte) error {
	type plain Account
	aux := struct {
		*plain
		Password string `json:"password"`
	}{plain: (*plain)(a)}
	err := json.Unmarshal(data, &aux)
	a.Secret = aux.Password
	return err
}

func round[T any](texts ...string) {
	for _, text := range texts {
		var v T
		err := json.Unmarshal([]byte(text), &v)
		data, err2 := json.Marshal(v)
		println(string(data), err == nil, err2 == nil)
	}
}

func main() {
	round[User](`{}`, `{"id":1,"tags":["a"],"name":"n"}`)
	round[Hides](`{"id":"x","tags":["b"]}`)
	round[Pointer](`{}`, `{"N":1}`, `{"id":null}`, `{"tags":["c"],"N":2}`)
	round[PointerHides](`{"id":1}`, `{"id":1,"tags":["d"]}`)
	round[Lower](`{"A":1,"C":2}`)
	round[Named](`{"model":{"id":4},"inner":{"A":1},"text":"t"}`)
	round[Both](`{"X":1,"Y":2,"Same":3}`)
	round[Wins](`{"X":1,"Same":3}`)
	round[Nested](`{"X":5}`, `{"name":"only"}`, `{"id":7,"Y":1,"Extra":true}`)
	round[List](`{"items":[{"id":1,"name":"a"}],"next":{"id":2},"Total":9}`)
	round[Recursive](`{"N":3}`)
	round[Option](`{"id":1,"Q":2}`, `{"X":3}`)
	round[Account](`{"name":"a","password":"p"}`)
	round[[]User](`[{"id":1},{"id":2}]`)

	u := User{Name: "kept"}
	u.Bump()
	println(json.Unmarshal([]byte(`{"id":5}`), &u) == nil, u.ID, u.Name, u.Bump())
	m := &base.Model{ID: 1}
	p := Pointer{Model: m}
	println(json.Unmarshal([]byte(`{"id":6}`), &p) == nil, m.ID)
	var w Wins
	println(json.Unmarshal([]byte(`{"Same":3}`), &w) == nil, w.Left.Same, w.Tagged.Same)
	var h Hides
	println(json.Unmarshal([]byte(`{"id":"s"}`), &h) == nil, h.ID, h.Model.ID)
}
