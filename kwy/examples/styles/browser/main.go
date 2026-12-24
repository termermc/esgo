//go:build js

// Command browser is the whole app.
package main

import (
	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/styles/client"
)

func main() { kwy.Run(client.New) }
