//go:build !js

package kwy

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

// Assets are the files that package build created for the browser.
type Assets struct {
	files   fs.FS
	runtime assetFile
	islands map[string]assetFile
}

type assetFile struct {
	File    string   `json:"file"`
	Imports []string `json:"imports,omitempty"` // what else to preload
}

// ManifestName is the name of the file that lists the assets.
const ManifestName = "kwy.json"

// LoadAssets reads the assets in a directory, which is called _kwy in the output
// of package build.
func LoadAssets(files fs.FS) (*Assets, error) {
	data, err := fs.ReadFile(files, ManifestName)
	if err != nil {
		return nil, fmt.Errorf("kwy: the assets are missing; build the app first: %w", err)
	}
	var m struct {
		Runtime assetFile            `json:"runtime"`
		Islands map[string]assetFile `json:"islands"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("kwy: %s: %w", ManifestName, err)
	}
	return &Assets{files: files, runtime: m.Runtime, islands: m.Islands}, nil
}

// Options configures Handler.
type Options struct {
	Assets *Assets
	// Development shows mistakes and errors on the page, instead of only reporting
	// them with App.OnError.
	Development bool
}

// headers of requests from the browser part of Kwy, and of responses to them.
const (
	requestHeader = "X-Kwy-Request" // page or frame
	runtimeHeader = "X-Kwy-Runtime"
)

// Handler returns an HTTP handler for the app and its assets. It rejects forms from
// other sites.
func (a *App) Handler(o Options) http.Handler {
	files := http.StripPrefix(AssetsPath, http.FileServerFS(o.Assets.files))
	pages := http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { a.serve(w, req, o) }))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !strings.HasPrefix(req.URL.Path, AssetsPath) {
			pages.ServeHTTP(w, req)
			return
		}
		if o.Development {
			w.Header().Set("Cache-Control", "no-cache")
		} else {
			// The names contain a hash.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, req)
	})
}

func (a *App) serve(w http.ResponseWriter, req *http.Request, o Options) {
	c := &Context{
		Method: req.Method, Path: req.URL.EscapedPath(), Framed: req.Header.Get(requestHeader) == "frame",
		ctx: req.Context(), query: values{req.URL.Query()}, native: request{req, w.Header()},
	}
	switch req.Method {
	case http.MethodHead:
		c.Method = http.MethodGet
	case http.MethodGet:
	case http.MethodPost:
		if err := req.ParseMultipartForm(32 << 20); err != nil && err != http.ErrNotMultipart {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		c.form = values{req.PostForm}
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	header := w.Header()
	header.Add("Vary", requestHeader)
	page := a.respond(c)
	if c.redirect != "" {
		http.Redirect(w, req, c.redirect, http.StatusSeeOther)
		return
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set(runtimeHeader, AssetsPath+o.Assets.runtime.File)
	r := &renderer{app: a, assets: o.Assets, development: o.Development, c: c, ids: new(int)}
	if req.Header.Get(requestHeader) != "" {
		r.mode = partial
	}
	var text string
	if c.Framed {
		r.write(page)
		text = r.b.String()
	} else {
		text = r.page("ok", req.URL.RequestURI(), func() { r.write(a.layout(c, r.marked(page))) })
	}
	if r.err != nil {
		a.report(r.err)
		header.Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "<!doctype html><title>Error</title><h1>Mistake in "+html.EscapeString(c.Path)+"</h1><p>"+html.EscapeString(r.err.Error()))
		return
	}
	w.WriteHeader(c.Status)
	io.WriteString(w, text)
	for len(r.pending) > 0 {
		http.NewResponseController(w).Flush()
		p := r.pending[0]
		r.pending = r.pending[1:]
		select {
		case sub := <-p.done:
			if sub.err != nil {
				a.report(sub.err)
				sub.b.Reset()
				sub.b.WriteString("<p>Mistake: " + html.EscapeString(sub.err.Error()) + "</p>")
			}
			// The empty comment tells that the template is complete.
			io.WriteString(w, `<template data-kwy-frame="`+p.id+`">`+sub.b.String()+"</template><!---->")
			r.pending = append(r.pending, sub.pending...)
		case <-req.Context().Done():
			return
		}
	}
	if !c.Framed {
		io.WriteString(w, pageEnd)
	}
}
