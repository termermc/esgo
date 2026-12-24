//go:build js

// Command browser is the whole app.
package main

import (
	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/friends/app"
)

func main() { kwy.Run(app.New(app.NewState())) }
