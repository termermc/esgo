//go:build js

package main

import (
	"encoding/json/v2"

	"pkg.termer.net/esgo/dom"
	"pkg.termer.net/esgo/example/ui"
)

func main() {
	var props Props
	data, _ := dom.ByID("props")
	if err := json.Unmarshal([]byte(data.Text()), &props); err != nil {
		panic(err)
	}
	root, _ := dom.ByID("root")
	ui.Hydrate(root, Page, props)
}
