package main

import "encoding/json"

type Addr struct {
	City string `json:"city"`
}

type Person struct {
	Name    string            `json:"name"`
	Age     int               `json:"age,omitempty"`
	Admin   bool              `json:"admin"`
	Skip    string            `json:"-"`
	Addr    Addr              `json:"addr"`
	Boss    *Person           `json:"boss"`
	Tags    []string          `json:"tags"`
	Addrs   []Addr            `json:"addrs"`
	Meta    map[string]string `json:"meta"`
	ByName  map[string]Addr
	private int
}

func main() {
	var p Person
	p.Skip = "kept"
	data := `{"name":"Ann","age":3,"admin":true,"Skip":"no","addr":{"city":"X"},"boss":{"name":"Bob"},"tags":["a","b"],"addrs":[{"city":"Y"}],"meta":{"k":"v"},"ByName":{"q":{"city":"Z"}},"extra":1}`
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		println("error")
	}
	println(p.Name, p.Age, p.Admin, p.Skip, p.Addr.City, p.Boss.Name, p.Boss.Boss == nil)
	println(len(p.Tags), p.Tags[1], p.Addrs[0].City, p.Meta["k"], p.ByName["q"].City, len(p.Boss.Tags), p.private)
	var e Person
	err := json.Unmarshal([]byte("{bad"), &e)
	println(err != nil)
	println(json.Unmarshal([]byte(`{"name":null,"tags":null}`), &p) == nil, p.Name)
}
