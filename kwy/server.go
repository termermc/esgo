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
	"sync/atomic"
)

// Assets are the files that package build created for the browser.
type Assets struct {
	files       http.Handler
	path        string // of their URLs, with a slash at both ends
	runtime     assetFile
	islands     map[string]assetFile
	development bool
	styles      string   // where the files handler has the current styles during development
	styled      []string // packages with styles whose code is for the browser
	urls        atomic.Pointer[sheetURLs]
}

type assetFile struct {
	File    string   `json:"file"`
	ID      string   `json:"id,omitempty"`      // of an island, in HTML
	Imports []string `json:"imports,omitempty"` // what else to preload
	Styles  []string `json:"styles,omitempty"`  // packages with styles in these files
}

// LoadAssets returns the assets of an earlier build. files has the files that the
// browser needs, and manifest is the content of build.Config.Manifest.
func LoadAssets(files fs.FS, manifest []byte) (*Assets, error) {
	return NewAssets(http.FileServerFS(files), manifest)
}

// NewAssets is like LoadAssets, but with a handler for the files. It gets requests
// without Path.
func NewAssets(files http.Handler, manifest []byte) (*Assets, error) {
	var m struct {
		Path        string               `json:"path"`
		Runtime     assetFile            `json:"runtime"`
		Islands     map[string]assetFile `json:"islands"`
		Development bool                 `json:"development"`
		Styles      string               `json:"styles"`
		Styled      []string             `json:"styled"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return nil, fmt.Errorf("kwy: invalid manifest: %w", err)
	}
	if len(m.Path) < 3 || m.Path[0] != '/' || m.Path[len(m.Path)-1] != '/' || m.Runtime.File == "" {
		return nil, errors.New("kwy: the manifest is not from this version of Kwy")
	}
	return &Assets{files: files, path: m.Path, runtime: m.Runtime, islands: m.Islands, development: m.Development, styles: m.Styles, styled: m.Styled}, nil
}

// Path returns the path of the URLs of the files, with a slash at both ends.
func (a *Assets) Path() string { return a.path }

// ServeHTTP serves the files. App.Handler does that too, so this is only for apps that
// do not use it.
func (a *Assets) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if !strings.HasPrefix(req.URL.Path, a.path) || strings.HasSuffix(req.URL.Path, "/") {
		http.NotFound(w, req) // instead of a list of the files
		return
	}
	if a.development {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		// The names contain a hash.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	if a.serveStyles(w, strings.TrimPrefix(req.URL.Path, a.path)) {
		return
	}
	http.StripPrefix(a.path, a.files).ServeHTTP(w, req)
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
	// TrustedOrigins may send forms to the app, such as https://example.com. The site's own
	// is only needed if a proxy changes the Host header, for browsers from before 2023.
	TrustedOrigins []string
}

const defaultMaxForm = 10 << 20

// headers of requests from the browser part of Kwy, and of responses to them.
const (
	requestHeader = "X-Partial" // page or frame
	runtimeHeader = "X-App-Version"
	// wholeHeader is set if the content is for the whole page, and not for the frame
	// that requested it.
	wholeHeader = "X-App-Page"
	// locationHeader has a URL that the whole page must go to. The status is 204, because
	// scripts never see the Location of a redirect, and cannot follow it to other sites.
	locationHeader = "X-App-Location"
	// redirectHeader has the URL of a redirect that has a fragment. The status is 204 and
	// the browser part of Kwy follows it, because fetch does not tell it the fragment.
	redirectHeader = "X-App-Redirect"
	// stylesHeader has the URLs of the style sheets for the content of a frame. Pages
	// have them in their HTML.
	stylesHeader = "X-App-Styles"
)

// Handler returns an HTTP handler for the app and its assets. It rejects forms from
// other sites. It panics if one of the TrustedOrigins is not valid.
func (a *App) Handler(o Options) http.Handler {
	protection := http.NewCrossOriginProtection()
	for _, origin := range o.TrustedOrigins {
		if err := protection.AddTrustedOrigin(origin); err != nil {
			panic("kwy: Options.TrustedOrigins: " + err.Error())
		}
	}
	pages := protection.Handler(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { a.serve(w, req, o) }))
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, o.Assets.path) {
			o.Assets.ServeHTTP(w, req)
			return
		}
		pages.ServeHTTP(w, req)
	})
}

// ShellHandler serves an app that only runs in the browser: its assets, and for all other
// paths a page that shows loading until the content is there. It is mostly for
// development, since the files from build.Assets and build.Shell need no Go server.
func (a *App) ShellHandler(assets *Assets, loading Node) (http.Handler, error) {
	text, err := a.ExportShell(assets, loading)
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if strings.HasPrefix(req.URL.Path, assets.path) {
			assets.ServeHTTP(w, req)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		io.WriteString(w, text)
	}), nil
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

// redirect sends the browser to a URL. If whole is set, a frame must not show it.
func redirect(w http.ResponseWriter, req *http.Request, c *Context, url string, whole bool) {
	w.Header().Set("Cache-Control", "no-store")
	kind := req.Header.Get(requestHeader)
	name := redirectHeader
	if c.external(url) || whole && kind == "frame" {
		name = locationHeader
	}
	if kind == "" || name == redirectHeader && !strings.Contains(url, "#") {
		http.Redirect(w, req, url, http.StatusSeeOther)
		return
	}
	escaped := ""
	for i := range len(url) {
		if b := url[i]; b <= ' ' || b >= 0x7f {
			escaped += fmt.Sprintf("%%%02X", b) // as http.Redirect does
		} else {
			escaped += string(b)
		}
	}
	w.Header().Set(name, escaped)
	w.WriteHeader(http.StatusNoContent)
}

func (a *App) serve(w http.ResponseWriter, req *http.Request, o Options) {
	c := &Context{
		Method: req.Method, Path: req.URL.EscapedPath(), Framed: req.Header.Get(requestHeader) == "frame",
		ctx: req.Context(), rawQuery: req.URL.RawQuery, native: request{req, w.Header()},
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
	if c.redirect != "" {
		redirect(w, req, c, c.redirect, c.whole)
		return
	}
	if c.whole {
		if framed {
			header.Set(wholeHeader, "true")
		}
		framed, c.Framed, outer = false, false, ""
	}
	r := &renderer{b: newBuffer(), app: a, assets: o.Assets, development: o.Development, c: c, url: req.URL.RequestURI(), ids: new(int)}
	if outer != "" && !unchanged(c.Status) {
		inner := &inner{c: c, node: page}
		r.inner = inner
		c = &Context{Method: http.MethodGet, Path: outer, ctx: c.ctx, native: c.native}
		page = a.respond(c)
		if c.Status < 400 {
			c.Status = inner.c.Status
		}
		r.c = c
	}
	if header.Get("Cache-Control") == "" {
		if c.Status >= 400 {
			header.Set("Cache-Control", "no-store")
		} else {
			// Pages can be for one user, so only the user's browser may keep them.
			header.Set("Cache-Control", "private, no-cache")
		}
	}
	if unchanged(c.Status) {
		w.WriteHeader(c.Status)
		return
	}
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set(runtimeHeader, o.Assets.path+o.Assets.runtime.File)
	if req.Header.Get(requestHeader) != "" {
		r.mode = partial
	}
	if framed {
		r.write(&page)
		if urls := r.styleURLs(); urls != nil {
			header.Set(stylesHeader, strings.Join(urls, " "))
		}
	} else {
		state := "ok"
		if s := c.status(); s != "" {
			state = s
		}
		r.page(state, req.URL.RequestURI(), func() { r.layout(page) })
	}
	if r.location != "" {
		redirect(w, req, c, r.location, true)
		return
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
	w.Write(r.b.Bytes())
	free(r.b)
	r.b = nil
	// Frames are sent as soon as each is ready. Those inside another follow it.
	type ready struct {
		id  string
		sub *renderer
	}
	finished := make(chan ready)
	waiting := 0
	wait := func(list []*pending) {
		for _, p := range list {
			waiting++
			go func() {
				select {
				case finished <- ready{p.id, <-p.done}:
				case <-req.Context().Done():
				}
			}()
		}
	}
	wait(r.pending)
	for waiting > 0 {
		http.NewResponseController(w).Flush()
		select {
		case f := <-finished:
			waiting--
			sub := f.sub
			if sub.panicked != nil {
				panic(sub.panicked) // net/http ends the connection
			}
			status := sub.c.status()
			if sub.err != nil {
				a.report(sub.err)
				status = "500"
				sub.b.Reset()
				sub.b.WriteString("<p>Mistake: " + html.EscapeString(sub.err.Error()) + "</p>")
			}
			// The empty comment tells that the template is complete.
			attrs := ""
			if sub.location != "" {
				attrs = ` data-location="` + html.EscapeString(sub.location) + `"`
			} else if status != "" {
				attrs = ` data-status="` + status + `"`
			}
			if len(sub.styles) > 0 {
				attrs += ` data-styles="` + html.EscapeString(strings.Join(sub.styleURLs(), " ")) + `"`
			}
			io.WriteString(w, `<template data-frame="`+f.id+`"`+attrs+`>`)
			w.Write(sub.b.Bytes())
			free(sub.b)
			sub.b = nil
			io.WriteString(w, "</template><!---->")
			wait(sub.pending)
		case <-req.Context().Done():
			return
		}
	}
	if !framed {
		io.WriteString(w, pageEnd)
	}
}
