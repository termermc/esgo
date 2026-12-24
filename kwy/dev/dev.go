// Package dev runs the server of an app for the command "kwy dev". Only the code that
// the command generates uses it.
package dev

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"pkg.termer.net/kwy"
)

// Variable is the name of the environment variable that has the Settings, as JSON.
const Variable = "KWY_DEV"

// Settings is what the command tells the server.
type Settings struct {
	// Control is an address that the server connects to. It sends a line with Token and
	// its own address once it is ready, and stops when the connection ends.
	Control, Token string
	// Manifest describes the assets, which the command serves itself.
	Manifest []byte
}

// Site is what an app needs to run with "kwy dev". It can also have these methods:
//
//	Handler(pages http.Handler) http.Handler
//	Close() error
//
// Handler returns the handler for the whole site, given the one for App. Close is called
// before the server stops.
type Site interface{ App() *kwy.App }

// Handler returns the handler of a site. It is also useful for a program that serves it
// in production.
func Handler(s Site, o kwy.Options) http.Handler {
	h := s.App().Handler(o)
	if s, ok := s.(interface {
		Handler(pages http.Handler) http.Handler
	}); ok {
		return s.Handler(h)
	}
	return h
}

// Serve opens a site and serves it until the command stops it.
func Serve[S Site](open func() (S, error)) {
	if err := serve(open); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// stopTime is how long requests get to finish.
const stopTime = 500 * time.Millisecond

func serve[S Site](open func() (S, error)) error {
	var o Settings
	if err := json.Unmarshal([]byte(os.Getenv(Variable)), &o); err != nil {
		return errors.New("kwy: this program only works with the command kwy dev")
	}
	os.Unsetenv(Variable) // other programs must not get it
	control, err := net.Dial("tcp", o.Control)
	if err != nil {
		return err
	}
	stopped := make(chan struct{})
	go func() {
		io.Copy(io.Discard, control)
		close(stopped)
		// Open may still be running, or something may keep the server from stopping.
		time.Sleep(4 * stopTime)
		os.Exit(1)
	}()
	assets, err := kwy.NewAssets(http.NotFoundHandler(), o.Manifest)
	if err != nil {
		return err
	}
	site, err := open()
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := &http.Server{Handler: Handler(site, kwy.Options{Assets: assets, Development: true})}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	if _, err := fmt.Fprintf(control, "%s %s\n", o.Token, listener.Addr()); err != nil {
		return err
	}
	select {
	case err := <-failed:
		return err
	case <-stopped:
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopTime)
	defer cancel()
	server.Shutdown(ctx)
	if s, ok := any(site).(io.Closer); ok {
		if err := s.Close(); err != nil {
			log.Print(err)
		}
	}
	return nil
}
