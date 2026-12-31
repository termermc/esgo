// Command jsonmethods encodes and decodes types with MarshalJSON and UnmarshalJSON.
package main

import (
	"encoding/json/v2"
	"errors"

	"pkg.termer.net/esgo/compiler/testdata/run/jsonmethods/shape"
)

// Raw keeps the JSON as it is.
type Raw string

func (r Raw) MarshalJSON() ([]byte, error) {
	if r == "" {
		return []byte("null"), nil
	}
	return []byte(r), nil
}

func (r *Raw) UnmarshalJSON(data []byte) error { *r = Raw(data); return nil }

// User uses its own fields without its methods.
type User struct {
	Name string `json:"name"`
	Age  int    `json:"age"`
}

func (u User) MarshalJSON() ([]byte, error) {
	type plain User
	p := plain(u)
	p.Age++
	return json.Marshal(p)
}

// Plain is encoded and decoded without its methods, as is common in Go.
type Plain struct {
	Name  string `json:"name"`
	Where struct{ X, Y int }
	Reads int `json:"-"`
}

func (p Plain) MarshalJSON() ([]byte, error) {
	type plain Plain
	return json.Marshal(plain(p))
}

func (p *Plain) UnmarshalJSON(data []byte) error {
	type plain Plain
	p.Reads++
	return json.Unmarshal(data, (*plain)(p))
}

// Counter has a pointer receiver.
type Counter struct{ n int }

func (c *Counter) MarshalJSON() ([]byte, error) { return json.Marshal(c.n) }

func (c *Counter) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, &c.n) }

// Both prefers JSON.
type Both int

func (b Both) MarshalJSON() ([]byte, error) { return json.Marshal([]int{int(b)}) }
func (b Both) MarshalText() ([]byte, error) { return []byte("text"), nil }

// Key is a map key.
type Key int

func (k Key) MarshalJSON() ([]byte, error) { return json.Marshal(string(rune('a' + int(k)))) }
func (k *Key) UnmarshalJSON(data []byte) error {
	*k = Key(data[1] - 'a')
	return nil
}

// Box is generic.
type Box[T any] struct{ V T }

func (b Box[T]) MarshalJSON() ([]byte, error) { return json.Marshal(b.V) }

func (b *Box[T]) UnmarshalJSON(data []byte) error { return json.Unmarshal(data, &b.V) }

var errOdd = errors.New("odd")

type Even int

func (e Even) MarshalJSON() ([]byte, error) {
	if e%2 != 0 {
		return nil, errOdd
	}
	data, err := json.Marshal(int(e))
	return data, err
}

func (e *Even) UnmarshalJSON(data []byte) error {
	var n int
	_ = json.Unmarshal(data, &n)
	if n%2 != 0 {
		return errOdd
	}
	*e = Even(n)
	return nil
}

// Loops returns from a loop.
type Loops []int

func (l Loops) MarshalJSON() ([]byte, error) {
	for _, x := range l {
		if x > 1 {
			return json.Marshal(struct{ Big int }{x})
		}
	}
	return json.Marshal(len(l))
}

type Invalid int

func (Invalid) MarshalJSON() ([]byte, error) { return []byte("{bad"), nil }

type Item struct {
	Shape  shape.Shape     `json:"shape"`
	Shapes []shape.Shape   `json:"shapes"`
	Ptr    *shape.Shape    `json:"ptr"`
	List   shape.List      `json:"list"`
	Raw    Raw             `json:"raw"`
	Raws   map[string]Raw  `json:"raws"`
	Count  Counter         `json:"count"`
	Keys   map[Key]Even    `json:"keys"`
	Box    Box[Counter]    `json:"box"`
	Boxes  []Box[[]string] `json:"boxes"`
	Pair   [2]Even         `json:"pair"`
}

type Optional struct {
	Raw   Raw      `json:"raw,omitempty"`
	Zero  Even     `json:"zero,omitzero"`
	Even  Even     `json:"even,omitempty"`
	Both  Both     `json:"both,omitempty"`
	Count *Counter `json:"count,omitempty"`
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
	const text = `{"shape":{"kind":"circle","data":{"radius":1.5}},"shapes":[{"kind":"square","data":{"side":2}}],"ptr":{"kind":"square","data":{"side":3}},"list":"a b c","raw":[1,{"x":null}],"raws":{"k":"v"},"count":7,"keys":{"b":4},"box":9,"boxes":[["p","q"]],"pair":[2,4]}`
	item, err := decode[Item](text)
	println(err == nil, item.Shape.Circle.Radius, item.Shapes[0].Square.Side, item.Ptr.Square.Side, len(item.List), item.Raw, item.Raws["k"])
	println(item.Count.n, item.Keys[1], item.Box.V.n, item.Boxes[0].V[1], item.Pair[1])
	show(item)
	err = json.Unmarshal([]byte(`{"raw":null,"count":8,"ptr":null}`), &item)
	println(err == nil, item.Raw, item.Count.n, item.Ptr == nil, item.Shape.Circle.Radius)
}

func alone() {
	show(User{"Ann", 1})
	show(&User{"Bob", 2})
	show([]User{{"C", 3}})
	show(&Counter{4})
	show([]*Counter{nil, {5}})
	show(Both(6))
	show(map[Key]Both{2: 7})
	show(Loops{0, 5})
	show(Loops{0})
	show(shape.List{"x", "y"})
	data, err := Loops{3}.MarshalJSON()
	println(string(data), err == nil)
	data, err = User{"direct", 1}.MarshalJSON()
	println(string(data), err == nil)
	c, err := decode[Counter]("3")
	println(c.n, err == nil)
	r, err := decode[[]Raw](`[1,null,"s"]`)
	println(len(r), r[0], r[1], r[2], err == nil)
}

func plains() {
	p, err := decode[Plain](`{"name":"p","Where":{"X":1,"Y":2}}`)
	println(p.Name, p.Where.Y, p.Reads, err == nil)
	show(p)
	show(map[string]*Plain{"k": &p})
}

func failures() {
	_, err := json.Marshal(shape.Shape{})
	println(errors.Is(err, shape.ErrEmpty))
	_, err = json.Marshal([]Even{1})
	println(errors.Is(err, errOdd))
	_, err = json.Marshal(Invalid(1))
	println(err != nil)
	_, err = shape.Shape{}.MarshalJSON()
	println(errors.Is(err, shape.ErrEmpty))
	_, err = decode[Item](`{"shape":{"kind":"?"}}`)
	println(errors.Is(err, shape.ErrEmpty))
	_, err = decode[map[string]Even](`{"a":3}`)
	println(errors.Is(err, errOdd))
}

func main() {
	items()
	alone()
	plains()
	show(Optional{})
	show(Optional{Raw: "{}", Zero: 2, Both: 1, Count: &Counter{}})
	show(Optional{Raw: "0"})
	failures()
}
