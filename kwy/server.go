//go:build !js

package kwy

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
)

// Assets are the files that package build created for the browser.
type Assets struct {
	files   fs.FS
	path    string // of their URLs, with a slash at both ends
	runtime assetFile
	islands map[string]assetFile
}

type assetFile struct {
	File    string   `json:"file"`
	ID      string   `json:"id,omitempty"`      // of an island, in HTML
	Imports []string `json:"imports,omitempty"` // what else to preload
}

// LoadAssets returns the assets of an earlier build. files has the files that the
// browser needs, and manifest is the content of build.Config.Manifest.
func LoadAssets(files fs.FS, manifest []byte) (*Assets, error) {
	var m struct {
		Path    string               `json:"path"`
		Runtime assetFile            `json:"runtime"`
		Islands map[string]assetFile `json:"islands"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return nil, fmt.Errorf("kwy: invalid manifest: %w", err)
	}
	if len(m.Path) < 3 || m.Path[0] != '/' || m.Path[len(m.Path)-1] != '/' || m.Runtime.File == "" {
		return nil, errors.New("kwy: the manifest is not from this version of Kwy")
	}
	return &Assets{files: files, path: m.Path, runtime: m.Runtime, islands: m.Islands}, nil
}

// Options configures Handler.
type Options struct {
	Assets *Assets
	// Development shows mistakes and errors on the page, instead of only reporting
	// them with App.OnError.
	Development bool
	// MaxForm is how many bytes a form can have, including its files. The default is
	// 10 MB. Larger ones get the status 413.
	MaxForm int64
}

const defaultMaxForm = 10 << 20

// headers of requests from the browser part of Kwy, and of responses to them.
const (
	requestHeader = "X-Partial" // page or frame
	runtimeHeader = "X-App-Version"
)

// Handler returns an HTTP handler for the app and its assets. It rejects forms from
// other sites.
func (a *App) Handler(o Options) http.Handler {
	files := http.StripPrefix(o.Assets.path, http.FileServerFS(o.Assets.files))
	pages := http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { a.serve(w, req, o) }))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !strings.HasPrefix(req.URL.Path, o.Assets.path) {
			pages.ServeHTTP(w, req)
			return
		}
		if strings.HasSuffix(req.URL.Path, "/") {
			http.NotFound(w, req) // instead of a list of the files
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

// parseForm reads the form in the body of a request.
func parseForm(req *http.Request) error {
	// ParseMultipartForm would hide this error, so an incomplete form would look like
	// one with empty fields. An error that is only about the URL's query does not matter,
	// as for other requests.
	if err := req.ParseForm(); err != nil {
		if _, bad := url.ParseQuery(req.URL.RawQuery); bad == nil || err.Error() != bad.Error() {
			return err
		}
	}
	if err := req.ParseMultipartForm(32 << 20); err != nil && !errors.Is(err, http.ErrNotMultipart) {
		return err
	}
	return nil
}

func (a *App) serve(w http.ResponseWriter, req *http.Request, o Options) {
	c := &Context{
		Method: req.Method, Path: req.URL.EscapedPath(), Framed: req.Header.Get(requestHeader) == "frame",
		ctx: req.Context(), query: values{req.URL.Query()}, rawQuery: req.URL.RawQuery, native: request{req, w.Header()},
	}
	header := w.Header()
	switch req.Method {
	case http.MethodHead:
		c.Method = http.MethodGet
	case http.MethodGet:
	case http.MethodPost:
		limit := o.MaxForm
		if limit == 0 {
			limit = defaultMaxForm
		}
		req.Body = http.MaxBytesReader(w, req.Body, limit)
		if err := parseForm(req); err != nil {
			header.Set("Cache-Control", "no-store")
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				http.Error(w, "the form is too large", http.StatusRequestEntityTooLarge)
				return
			}
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		c.form = values{req.PostForm}
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		header.Set("Cache-Control", "no-store")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	header.Add("Vary", requestHeader)
	framed := c.Framed
	outer := ""
	route, params := a.find(c.Method, c.Path)
	if route == nil {
		if allowed := a.methods(c.Path); len(allowed) > 0 {
			header.Set("Allow", strings.Replace(strings.Join(allowed, ", "), "GET", "GET, HEAD", 1))
		}
	}
	if !framed && route != nil && route.inside != "" {
		outer = route.page(params)
		c.Framed = true
	}
	page := a.respond(c)
	r := &renderer{app: a, assets: o.Assets, development: o.Development, c: c, ids: new(int)}
	if outer != "" && c.redirect == "" {
		inner := &inner{c: c, node: page}
		r.inner = inner
		c = &Context{Method: http.MethodGet, Path: outer, ctx: c.ctx, query: parseQuery(""), native: c.native}
		page = a.respond(c)
		if c.Status < 400 {
			c.Status = inner.c.Status
		}
		r.c = c
	}
	if header.Get("Cache-Control") == "" {
		if c.redirect != "" || c.Status >= 400 {
			header.Set("Cache-Control", "no-store")
		} else {
			// Pages can be for one user, so only the user's browser may keep them.
			header.Set("Cache-Control", "private, no-cache")
		}
	}
	if c.redirect != "" {
		http.Redirect(w, req, c.redirect, http.StatusSeeOther)
		return
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set(runtimeHeader, o.Assets.path+o.Assets.runtime.File)
	if req.Header.Get(requestHeader) != "" {
		r.mode = partial
	}
	var text string
	if framed {
		r.write(page)
		text = r.b.String()
	} else {
		text = r.page("ok", req.URL.RequestURI(), func() { r.write(a.layout(c, r.marked(page))) })
	}
	if r.inner != nil && !r.inner.shown {
		r.problem(fmt.Errorf("%s has no frame for %s, although that is Inside it", c.Path, r.inner.c.Path))
	}
	if r.err != nil {
		a.report(r.err)
		header.Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, "<!doctype html><title>Error</title><h1>Mistake in "+html.EscapeString(c.Path)+"</h1><p>"+html.EscapeString(r.err.Error()))
		return
	}
	if c.Status >= 500 || r.failed {
		header.Set("Cache-Control", "no-store") // even if the action chose something else
	}
	w.WriteHeader(c.Status)
	io.WriteString(w, text)
	for len(r.pending) > 0 {
		http.NewResponseController(w).Flush()
		p := r.pending[0]
		r.pending = r.pending[1:]
		select {
		case sub := <-p.done:
			if sub.panicked != nil {
				panic(sub.panicked) // net/http ends the connection
			}
			if sub.err != nil {
				a.report(sub.err)
				sub.b.Reset()
				sub.b.WriteString("<p>Mistake: " + html.EscapeString(sub.err.Error()) + "</p>")
			}
			// The empty comment tells that the template is complete.
			io.WriteString(w, `<template data-frame="`+p.id+`">`+sub.b.String()+"</template><!---->")
			r.pending = append(r.pending, sub.pending...)
		case <-req.Context().Done():
			return
		}
	}
	if !framed {
		io.WriteString(w, pageEnd)
	}
}
