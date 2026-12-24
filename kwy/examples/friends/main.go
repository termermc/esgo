// Command friends builds an app that needs no server. Any file server works, if it
// serves index.html for paths without a file.
//
//	go run ./examples/friends
//	go run ./examples/friends -dev
//
// The second one serves it instead, and updates open pages when its code changes.
// Run it from the kwy directory.
package main

import (
	"flag"
	"log"
	"net/http"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/build"
)

const out = "examples/friends/dist"

func main() {
	addr := flag.String("addr", "localhost:8080", "`address` to listen on, with -dev")
	dev := flag.Bool("dev", false, "serve the app for development")
	flag.Parse()
	cfg := build.Config{Out: out, Browser: "./examples/friends/browser"}
	// Only the page around the app is needed here, and not its routes.
	shell := &kwy.App{Title: "Friends", Lang: "en"}
	loading := kwy.P(kwy.Text("Loading…"))
	if *dev {
		assets, err := build.Develop(cfg)
		if err != nil {
			log.Fatal(err)
		}
		h, err := shell.ShellHandler(assets, loading)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("http://%s", *addr)
		log.Fatal(http.ListenAndServe(*addr, h))
	}
	assets, err := build.Assets(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := build.Shell(out+"/index.html", shell, assets, loading); err != nil {
		log.Fatal(err)
	}
	log.Print("wrote ", out)
}
