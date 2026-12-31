// Command jsonbytes encodes and decodes bytes, which are base64 strings in JSON.
package main

import "encoding/json/v2"

type Raw []byte

type Hash [4]byte

// Level is a number in JSON, although it is a byte.
type Level byte

type Item struct {
	Data   []byte            `json:"data"`
	Omit   []byte            `json:"omit,omitempty"`
	Ptr    *[]byte           `json:"ptr,omitempty"`
	Raw    Raw               `json:"raw"`
	Hash   Hash              `json:"hash"`
	Fixed  [2]byte           `json:"fixed"`
	List   [][]byte          `json:"list"`
	Map    map[string][]byte `json:"map"`
	Levels []Level           `json:"levels"`
	Pair   [2]Level          `json:"pair"`
	One    byte              `json:"one"`
}

func show[T any](v T) {
	data, err := json.Marshal(v)
	println(string(data), err == nil)
}

func main() {
	show(Item{})
	bytes := []byte("héllo €")
	item := Item{Data: bytes, Omit: []byte{0}, Ptr: &bytes, Raw: Raw{255, 254}, Hash: Hash{1, 2, 3, 4}, Fixed: [2]byte{128, 0},
		List: [][]byte{{1}, nil, {}}, Map: map[string][]byte{"k": {7}}, Levels: []Level{1, 2}, Pair: [2]Level{3, 4}, One: 5}
	show(item)
	data, _ := json.Marshal(item)
	var back Item
	println(json.Unmarshal(data, &back) == nil)
	println(string(back.Data), back.Omit[0], string(*back.Ptr), back.Raw[1], back.Hash[3], back.Fixed[0], len(back.List), back.List[0][0], back.Map["k"][0], back.Levels[1], back.Pair[1], back.One)
	println(json.Unmarshal([]byte(`{"data":null,"raw":"","list":["AQ==",""]}`), &back) == nil, len(back.Data), len(back.Raw), len(back.List[1]), back.Hash[0])
	println(json.Unmarshal([]byte(`{"data":"-_"}`), &back) == nil)

	all := make([]byte, 256)
	for i := range all {
		all[i] = byte(i)
	}
	show(all)
	data, _ = json.Marshal(all)
	var same []byte
	println(json.Unmarshal(data, &same) == nil, string(same) == string(all))
	show([]byte(nil))
	show([]byte("ab"))
	show(Hash{9})

	big := make([]byte, 300_000)
	data, err := json.Marshal(big)
	println(len(data), err == nil)
}
