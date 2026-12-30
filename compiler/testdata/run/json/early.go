package main

import "encoding/json/v2"

// This file is before the one that declares the type.
func init() {
	var l late
	println(json.Unmarshal([]byte(`{"In": {"N": 3}}`), &l) == nil, l.In.N)
}
