//go:build js

package main

import (
	"encoding/json/v2"
	"syscall/js"

	"pkg.termer.net/esgo/example/dom"
	"pkg.termer.net/esgo/example/ui"
)

func main() {
	var props Props
	data := js.Value(dom.ByID("props")).Get("textContent").String()
	if err := json.Unmarshal([]byte(data), &props); err != nil {
		panic(err)
	}
	ui.Hydrate(dom.ByID("root"), Page, props)
}
