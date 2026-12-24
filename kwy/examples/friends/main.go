// Command friends builds an app that needs no server. Any file server works, if it
// serves index.html for paths without a file.
//
//	go run ./examples/friends
//
// Run it from the kwy directory.
package main

import (
	"log"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/build"
)

const out = "examples/friends/dist"

func main() {
	assets, err := build.Assets(build.Config{Out: out, Browser: "./examples/friends/browser"})
	if err != nil {
		log.Fatal(err)
	}
	// Only the page around the app is needed here, and not its routes.
	shell := &kwy.App{Title: "Friends", Lang: "en"}
	if err := build.Shell(out+"/index.html", shell, assets, kwy.P(kwy.Text("Loading…"))); err != nil {
		log.Fatal(err)
	}
	log.Print("wrote ", out)
}
