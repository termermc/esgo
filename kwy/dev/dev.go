// Package dev runs an app with the command "kwy dev". A program for production can use
// Handler, and only code that the command generates uses the rest.
package dev

import (
	"encoding/json"
	"io"
	"net/http"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
)

// Site is what an app needs to run with "kwy dev". It can also have these methods:
//
//	Handler(pages http.Handler) http.Handler
//	Close() error
//
// Handler returns the handler for the whole site, given the one for App. Close is called
// before the server stops. App and Handler can be called again for the same site, when
// their code or that of a component changes.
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

// Program is an app for package process.
type Program struct {
	open func() (Site, error)
	site Site
}

// New returns a program that opens a site.
func New[S Site](open func() (S, error)) *Program {
	return &Program{open: func() (Site, error) { return open() }}
}

// Open opens the site.
func (p *Program) Open() (err error) {
	p.site, err = p.open()
	return err
}

// Handler returns the handler of the site. The manifest describes the assets, which the
// command serves itself.
func (p *Program) Handler(manifest []byte) (http.Handler, error) {
	assets, err := kwy.NewAssets(http.NotFoundHandler(), manifest)
	if err != nil {
		return nil, err
	}
	h := Handler(p.site, kwy.Options{Assets: assets, Development: true})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The command asks for this itself, and never sends such requests of browsers.
		if r.URL.Path == assets.Path()+StylesPath {
			json.NewEncoder(w).Encode(css.Rules())
			return
		}
		h.ServeHTTP(w, r)
	}), nil
}

// StylesPath is where a Program has its styles, after the path of the assets.
const StylesPath = "@css"

// Close closes the site.
func (p *Program) Close() error {
	if s, ok := p.site.(io.Closer); ok {
		return s.Close()
	}
	return nil
}
