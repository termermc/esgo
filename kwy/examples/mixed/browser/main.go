//go:build js

// Command browser runs the live routes. Other pages come from files.
package main

import (
	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/mixed/app"
)

func main() { kwy.Run(app.Live()) }
