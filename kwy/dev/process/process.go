// Package process is how the command "kwy dev" and the server of an app talk to each
// other. Only the command and code that it generates use it.
//
// The server connects to the command, and both send lines of JSON. First the server
// prepares what it can while another one may still run, and then the command tells it to
// open the app. After that the command sends changes. The server stops when the
// connection ends.
package process

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"time"
)

// Variable is the name of the environment variable that has the Settings, as JSON.
const Variable = "KWY_DEV"

// Settings is what the command tells the server when it starts.
type Settings struct {
	Control string // the address that the server connects to
	Token   string // what the server must send first
}

// Command is a message to the server.
type Command struct {
	// Manifest describes the assets, which the command serves itself.
	Manifest []byte
	// Files are the paths of files that may have changed since the server was loaded, or
	// nil for the first message, which opens the app.
	Files []string
}

// Reply is a message from the server. There is one when it is ready to open the app, and
// one for each Command.
type Reply struct {
	Token string `json:",omitempty"` // only in the first one
	Addr  string `json:",omitempty"` // of the app, once it is open

	Changed bool     // whether the update changed the app
	Errors  []string // in the code of the app; nothing changed, or not all of it
	// Restart is why only another server can do what the command wants. If Rebuild is not
	// set, the same program can do it.
	Restart string
	Rebuild bool
	// Unsupported is why no server of this kind can run the app.
	Unsupported string
}

// Program is an app that a server runs. It can also have this method:
//
//	// Load prepares the program. Another server may still run.
//	Load() error
//
// And this one, after which the server calls Handler again:
//
//	// Update applies changes to files, and reports whether there were any.
//	Update(files []string) (changed bool, err error)
//
// If one of their errors has a method List() []string, those are errors in the code of
// the app. One from Update can have NeedsRebuild() bool, which is for Reply.Rebuild.
type Program interface {
	Open() error
	Handler(manifest []byte) (http.Handler, error)
	Close() error
}

// stopTime is how long requests get to finish.
const stopTime = 500 * time.Millisecond

// Run runs a program until the command stops it.
func Run(p Program) {
	if err := run(p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(p Program) error {
	var s Settings
	if err := json.Unmarshal([]byte(os.Getenv(Variable)), &s); err != nil {
		return errors.New("kwy: this program only works with the command kwy dev")
	}
	os.Unsetenv(Variable) // other programs must not get it
	conn, err := net.Dial("tcp", s.Control)
	if err != nil {
		return err
	}
	commands := make(chan Command)
	stopped := make(chan struct{})
	go func() {
		d := json.NewDecoder(conn)
		for {
			var c Command
			if d.Decode(&c) != nil {
				break
			}
			commands <- c
		}
		close(stopped)
		// The app may still be opening, or something may keep the server from stopping.
		time.Sleep(4 * stopTime)
		os.Exit(1)
	}()
	replies := json.NewEncoder(conn)

	first := Reply{Token: s.Token}
	if p, ok := p.(interface{ Load() error }); ok {
		if err := p.Load(); err != nil {
			if first.Errors = list(err); first.Errors == nil {
				first.Unsupported = err.Error()
			}
		}
	}
	if err := replies.Encode(first); err != nil {
		return err
	}
	var c Command
	select {
	case c = <-commands:
	case <-stopped:
		return nil
	}
	if err := p.Open(); err != nil {
		return err
	}
	h, err := p.Handler(c.Manifest)
	if err != nil {
		return err
	}
	var handler atomic.Pointer[http.Handler]
	handler.Store(&h)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		(*handler.Load()).ServeHTTP(w, r)
	})}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	if err := replies.Encode(Reply{Addr: listener.Addr().String()}); err != nil {
		return err
	}
	for {
		select {
		case err := <-failed:
			return err
		case c := <-commands:
			r, h := update(p, c)
			if h != nil {
				handler.Store(&h)
			}
			if err := replies.Encode(r); err != nil {
				return err
			}
			continue
		case <-stopped:
		}
		break
	}
	ctx, cancel := context.WithTimeout(context.Background(), stopTime)
	defer cancel()
	server.Shutdown(ctx)
	if err := p.Close(); err != nil {
		log.Print(err)
	}
	return nil
}

// update applies a command to a running program. The handler is nil if it stays the same.
func update(p Program, c Command) (Reply, http.Handler) {
	u, ok := p.(interface{ Update([]string) (bool, error) })
	if !ok {
		return Reply{Restart: "it is compiled", Rebuild: true}, nil
	}
	changed, err := u.Update(c.Files)
	if err != nil {
		if errs := list(err); errs != nil {
			return Reply{Errors: errs}, nil
		}
		e, ok := err.(interface{ NeedsRebuild() bool })
		return Reply{Restart: err.Error(), Rebuild: !ok || e.NeedsRebuild()}, nil
	}
	h, err := p.Handler(c.Manifest)
	if err != nil {
		return Reply{Restart: err.Error()}, nil // the new server shows the error
	}
	return Reply{Changed: changed}, h
}

func list(err error) []string {
	if e, ok := err.(interface{ List() []string }); ok {
		return e.List()
	}
	return nil
}
