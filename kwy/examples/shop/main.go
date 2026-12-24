// Command shop builds and serves the shop, or writes it as static files:
//
//	go run ./examples/shop
//	go run ./examples/shop -static
//
// Run it from the kwy directory.
package main

import (
	"flag"
	"log"
	"net/http"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/build"
	"pkg.termer.net/kwy/examples/shop/app"
)

const out = "examples/shop/dist"

func main() {
	addr := flag.String("addr", "localhost:8080", "`address` to listen on")
	static := flag.Bool("static", false, "write static files instead")
	dev := flag.Bool("dev", false, "show mistakes, and update open pages when islands change")
	flag.Parse()
	cfg := build.Config{Out: out, Packages: []string{"./examples/shop/..."}}
	create := build.Assets
	if *dev && !*static {
		create = build.Develop
	}
	assets, err := create(cfg)
	if err != nil {
		log.Fatal(err)
	}
	shop, _ := app.New()
	if *static {
		if err := build.Pages(out, shop, assets, "/", "/albums/blue", "/albums/kind", "/albums/low"); err != nil {
			log.Fatal(err)
		}
		log.Print("wrote ", out)
		return
	}
	log.Printf("http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, shop.Handler(kwy.Options{Assets: assets, Development: *dev})))
}
