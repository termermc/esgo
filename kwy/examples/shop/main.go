// Command shop builds and serves the shop, or writes it as static files:
//
//	go run ./examples/shop
//	go run ./examples/shop -static
//	go run ./cmd/kwy dev ./examples/shop/app
//
// The last one is for development. Run it from the kwy directory.
package main

import (
	"flag"
	"log"
	"net/http"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/build"
	"pkg.termer.net/kwy/dev"
	"pkg.termer.net/kwy/examples/shop/app"
)

const out = "examples/shop/dist"

func main() {
	addr := flag.String("addr", "localhost:8080", "`address` to listen on")
	static := flag.Bool("static", false, "write static files instead")
	flag.Parse()
	assets, err := build.Assets(build.Config{Out: out, Packages: []string{"./examples/shop/..."}})
	if err != nil {
		log.Fatal(err)
	}
	shop, err := app.Open()
	if err != nil {
		log.Fatal(err)
	}
	if *static {
		if err := build.Pages(out, shop.App(), assets, "/", "/albums/blue", "/albums/kind", "/albums/low"); err != nil {
			log.Fatal(err)
		}
		log.Print("wrote ", out)
		return
	}
	log.Printf("http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, dev.Handler(shop, kwy.Options{Assets: assets})))
}
