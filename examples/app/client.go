//go:build js

package main

import (
	"encoding/json"
	"syscall/js"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/ui"
)

func main() {
	var props Props
	data := js.Value(dom.ByID("props")).Get("textContent").String()
	if err := json.Unmarshal([]byte(data), &props); err != nil {
		panic(err)
	}
	ui.Hydrate(dom.ByID("root"), Page, props)
}
