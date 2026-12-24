// Command kwy helps to develop apps:
//
//	kwy dev [flags] [package]
//
// It serves an app, and changes open pages when its code does, without loading them
// again. The package, which is the one in the current directory by default, must have a
// function Open that returns the app's site and an error. See the package
// pkg.termer.net/kwy/dev for what a site is.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"pkg.termer.net/kwy/build"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 || os.Args[1] != "dev" {
		fmt.Fprintln(os.Stderr, "usage: kwy dev [flags] [package]")
		os.Exit(2)
	}
	flags := flag.NewFlagSet("kwy dev", flag.ExitOnError)
	addr := flags.String("addr", "localhost:8080", "`address` to listen on")
	browser := flags.String("browser", "", "main `package` for the browser, if it calls kwy.Run")
	path := flags.String("path", "", "URL `path` of the files for the browser (default /_app/)")
	yaegi := flags.Bool("yaegi", false, "interpret the packages that use Kwy, so that most changes need no build (experimental)")
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "usage: kwy dev [flags] [package]")
		flags.PrintDefaults()
	}
	flags.Parse(os.Args[2:])
	if flags.NArg() > 1 {
		flags.Usage()
		os.Exit(2)
	}
	pkg := flags.Arg(0)
	if pkg == "" {
		pkg = "."
	}
	listener, err := net.Listen("tcp", *addr) // before building, in case it is in use
	if err != nil {
		log.Fatal(err)
	}
	s, err := build.NewDevServer(build.Config{Browser: *browser, Path: *path}, pkg)
	if err != nil {
		log.Fatal(err)
	}
	if *yaegi {
		if err := s.Interpret(); err != nil {
			log.Fatal(err)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		s.Run(ctx)
		close(done)
	}()
	server := &http.Server{Handler: s}
	go func() { log.Fatal(server.Serve(listener)) }()
	log.Printf("http://%s", listener.Addr())
	<-done
}
