package main

import _ "embed"

//go:embed data/a.txt
var text string

var (
	//go:embed "data/b.bin"
	binary []byte

	// A JSON file.
	//
	//go:embed c.json
	json []byte
)

func main() {
	println(text)
	println(len(binary), binary[0], binary[2], string(binary[3:]))
	json[0] = '['
	println(string(json))
}
