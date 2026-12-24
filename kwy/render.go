//go:build !js

package kwy

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/weburl"
	"pkg.termer.net/kwy/css"
)

// The HTML has comments that tell the browser where the parts of a page are. Each
// has a matching <!--]--> among its siblings.
//
//	<!--[f STATE ID NAME SRC-->      a frame
//	<!--[i WHEN URL ID KEY JSON-->   an island and its props
//	<!--[s-->                        children of an island
//	<!--[c-->                        a page's content, inside the layout
//	<!--[h-->                        UnsafeHTML in an island
//	<!--[p-->                        what the head has only for this page
//
// STATE is ok if the content is there, wait if a template with the ID follows,
// load if the browser must load it, and lazy if it must do so once visible. If the
// content is there but its HTTP status is not a success, STATE is that status.
//
// A template that follows has the content in <template data-frame="ID">. It has
// data-status for a status that is not a success, and data-location if the whole page
// must go to another URL, and data-styles with the style sheets that it needs.
//
// The style sheets of a page are <link rel="stylesheet" data-sheet>. For those of code
// that loads later, the runtime's script has data-sheets, which is a JSON object with the
// URLs for each package that has its own.
//
// Nothing that a production build sends mentions Kwy, or the paths of the app's Go
// packages.
const endMark = "<!--]-->"

// maxDepth is how many frames can be inside each other.
const maxDepth = 20

type mode int

const (
	streaming mode = iota // a page, whose slow frames follow later
	partial               // for the browser part of Kwy, which loads slow frames itself
	exporting             // a static file
)

type renderer struct {
	app         *App
	assets      *Assets
	development bool
	mode        mode
	c           *Context // of the page or frame being rendered
	url         string   // of the request
	depth       int
	inner       *inner // or nil

	b        strings.Builder
	island   bool // inside an island, where handlers work
	preloads []string
	styles   []string // names of sheets, without the global one
	pending  []*pending
	lazy     []string // sources of lazy frames
	ids      *int
	failed   bool   // a frame in it has an error
	location string // where the whole page must go instead, because of a frame
	err      error  // the first problem in development
	panicked any    // what a frame in a goroutine panicked with, if contents did not handle it
}

// inner is the response for the frame of a page that was requested by the frame's URL.
type inner struct {
	c     *Context
	node  Node
	shown bool
}

// pending is a frame that is sent after the page.
type pending struct {
	id   string
	done chan *renderer
}

// status returns a status that the browser must know, or an empty string.
func (c *Context) status() string {
	if c.Status >= 400 || unchanged(c.Status) {
		return strconv.Itoa(c.Status)
	}
	return ""
}

// problem reports a mistake in the app.
func (r *renderer) problem(err error) {
	if r.development {
		if r.err == nil {
			r.err = err
		}
		return
	}
	r.app.report(err)
}

func mark(kind string, fields ...string) string {
	s := "<!--[" + kind
	for _, f := range fields {
		s += " " + strings.ReplaceAll(weburl.EscapeComponent(f), "%2F", "/")
	}
	return s + "-->"
}

func (r *renderer) write(n Node) {
	switch {
	case n.component != nil:
		r.component(n)
		return
	case n.frame != nil:
		r.frame(n.frame)
		return
	case n.slot != nil:
		r.slot(n.slot)
		return
	case n.tag == textTag:
		r.b.WriteString(html.EscapeString(n.text))
		return
	case n.tag == htmlTag:
		r.unsafe(n.text)
		return
	case n.tag != "":
		r.element(n)
		return
	}
	for _, kid := range n.kids {
		r.write(kid)
	}
}

func (r *renderer) unsafe(html string) {
	if hasMarks(html) {
		r.problem(errMarks)
		html = ""
	}
	if r.island {
		// The component must know where it ends.
		html = mark("h") + html + endMark
	}
	r.b.WriteString(html)
}

func (r *renderer) element(n Node) {
	if !validName(n.tag) {
		r.problem(fmt.Errorf("%q is not a valid element name", n.tag))
		return
	}
	if !r.island {
		if len(n.events) > 0 {
			r.problem(fmt.Errorf("the %s handler of a <%s> never runs, because it is not in an island", n.events[0].name, n.tag))
		} else if n.ref != nil {
			r.problem(fmt.Errorf("the Ref of a <%s> never runs, because it is not in an island", n.tag))
		}
	}
	r.b.WriteString("<" + n.tag)
	if n.key != "" && !r.island {
		r.b.WriteString(` data-key="` + html.EscapeString(n.key) + `"`)
	}
	value := ""
	for _, a := range n.attrs {
		if !validName(a.name) {
			r.problem(fmt.Errorf("%q is not a valid attribute name", a.name))
			continue
		}
		if !a.safe(n.tag) {
			r.problem(fmt.Errorf("the %s of a <%s> is a URL that runs a script, so it was left out", a.name, n.tag))
			continue
		}
		if a.name == "value" && (n.tag == "textarea" || n.tag == "select") {
			value = a.value // there is no such attribute
			continue
		}
		if a.name == "class" {
			for name := range strings.FieldsSeq(a.value) {
				r.style(css.SheetOf(name))
			}
		}
		r.b.WriteString(" " + a.name + `="` + html.EscapeString(a.value) + `"`)
	}
	r.b.WriteString(">")
	switch n.tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "link", "meta", "source", "track", "wbr":
		return // these have no end tag
	case "script", "style":
		// Their content is not escaped, and cannot contain their end tag.
		for _, kid := range n.kids {
			if strings.Contains(strings.ToLower(kid.text), "</"+n.tag) || strings.Contains(kid.text, "<!--") {
				r.problem(fmt.Errorf("text in <%s> must not contain its end tag or <!--", n.tag))
				continue
			}
			r.b.WriteString(kid.text)
		}
	case "textarea":
		if value != "" {
			r.b.WriteString("\n" + html.EscapeString(value)) // the first line break is ignored
			break
		}
		fallthrough
	default:
		kids := n.kids
		if n.tag == "select" && value != "" {
			kids = selected(kids, value)
		}
		for _, kid := range kids {
			r.write(kid)
		}
	}
	r.b.WriteString("</" + n.tag + ">")
}

// selected returns the content of a select element with one option selected.
func selected(nodes []Node, value string) []Node {
	out := slices.Clone(nodes)
	for i, n := range out {
		if n.tag == "option" && slices.Contains(n.attrs, attr{"value", value}) {
			out[i].attrs = append(slices.Clone(n.attrs), attr{"selected", ""})
		} else if n.tag == "optgroup" || n.tag == "" {
			out[i].kids = selected(n.kids, value)
		}
	}
	return out
}

func validName(s string) bool {
	return s != "" && !strings.ContainsAny(s, " \t\r\n\f\"'<>/=\x00")
}

func (r *renderer) component(n Node) {
	in := &instance{children: Node{kids: n.kids}}
	is := n.component.island
	if is == nil || r.island {
		r.write(r.render(n.component, in))
		return
	}
	var kids *slot
	if len(n.kids) > 0 {
		kids = &slot{kids: n.kids}
		in.children = Node{slot: kids}
	}
	props, err := is.props()
	if err != nil {
		r.problem(fmt.Errorf("the props of island %s: %w", is.name, err))
		return
	}
	src, id := "", ""
	if f, ok := r.assets.islands[is.name]; ok {
		src, id = r.assets.path+f.File, f.ID
		r.stylesOf(f)
		if is.when == WhenLoaded {
			r.preload(f)
		}
	} else {
		r.problem(fmt.Errorf("island %s has no browser code; build the app again, and check that its package is one of those in build.Config.Packages", is.name))
	}
	// JSON from Go has < and > escaped, so it cannot end the comment.
	r.b.WriteString(strings.TrimSuffix(mark("i", string(is.when), src, id, n.key), "-->") + " " + string(props) + "-->")
	r.island = true
	r.write(r.render(n.component, in))
	r.island = false
	if kids != nil && !kids.used {
		// The island may show them later.
		r.b.WriteString("<template data-children>")
		r.slot(kids)
		r.b.WriteString("</template>")
	}
	r.b.WriteString(endMark)
}

// render returns the content of a component, or nothing if it panics.
func (r *renderer) render(c *component, in *instance) (n Node) {
	defer func() {
		if v := recover(); v != nil {
			r.failed = true
			r.problem(fmt.Errorf("a component failed: %w", panicked(v)))
		}
	}()
	c.start(in)
	return in.render()
}

func (r *renderer) preload(f assetFile) {
	if f.File == "" {
		return // the page finds it, see build.Develop
	}
	for _, path := range append([]string{f.File}, f.Imports...) {
		if !slices.Contains(r.preloads, path) {
			r.preloads = append(r.preloads, path)
		}
	}
}

func (r *renderer) slot(s *slot) {
	if s.used {
		r.problem(errors.New("an island rendered its Children more than once"))
		return
	}
	s.used = true
	was := r.island
	r.island = false
	r.b.WriteString(mark("s"))
	for _, kid := range s.kids {
		r.write(kid)
	}
	r.b.WriteString(endMark)
	r.island = was
}

func (r *renderer) frame(f *frameSpec) {
	if !strings.HasPrefix(f.src, "/") || strings.HasPrefix(f.src, "//") {
		r.problem(fmt.Errorf("the source of a frame must be a path that starts with a slash, not %q", f.src))
		return
	}
	state := "ok"
	src := f.src
	own := false
	if path, _ := split(f.src); r.inner != nil && !r.inner.shown && unescape(path) == unescape(r.inner.c.Path) {
		own = true
		r.inner.shown = true
		src = r.inner.c.URL()
	}
	switch {
	case own:
	case f.load == Lazy:
		state = "lazy"
		r.lazy = append(r.lazy, f.src)
	case f.load == InBrowser:
		state = "load"
	case f.fallback != nil && r.mode == partial:
		state = "load"
	case f.fallback != nil && r.mode == streaming:
		state = "wait"
	}
	*r.ids++
	id := strconv.Itoa(*r.ids)
	var sub *renderer
	status := ""
	if own {
		status = r.inner.c.status()
	} else if state == "ok" {
		sub = r.sub()
		sub.contents(f.src)
		status = sub.c.status()
	}
	if status != "" {
		state = status
	}
	r.b.WriteString(mark("f", state, id, f.name, src))
	if own {
		c, inner, island := r.c, r.inner, r.island
		r.c, r.island = inner.c, false
		r.write(inner.node)
		r.c, r.island = c, island
	} else if sub != nil {
		r.include(sub)
	} else if f.fallback != nil {
		r.write(*f.fallback)
	}
	r.b.WriteString(endMark)
	if state != "wait" {
		return
	}
	p := &pending{id: id, done: make(chan *renderer, 1)}
	r.pending = append(r.pending, p)
	sub = r.sub()
	sub.ids = new(int)
	*sub.ids = *r.ids * 1000 // it runs at the same time, so it needs its own IDs
	go func() {
		defer func() {
			sub.panicked = recover() // it would stop the server here
			p.done <- sub
		}()
		sub.contents(f.src)
	}()
}

// sub returns a renderer for a frame inside r.
func (r *renderer) sub() *renderer {
	return &renderer{app: r.app, assets: r.assets, development: r.development, mode: r.mode, c: r.c, url: r.url, depth: r.depth + 1, ids: r.ids}
}

// include writes what sub has rendered to r.
func (r *renderer) include(sub *renderer) {
	r.b.WriteString(sub.b.String())
	for _, path := range sub.preloads {
		if !slices.Contains(r.preloads, path) {
			r.preloads = append(r.preloads, path)
		}
	}
	for _, name := range sub.styles {
		r.style(name)
	}
	r.pending = append(r.pending, sub.pending...)
	r.lazy = append(r.lazy, sub.lazy...)
	r.failed = r.failed || sub.failed
	if r.location == "" {
		r.location = sub.location
	}
	if r.err == nil {
		r.err = sub.err
	}
}

// contents writes the content of a URL to r, which is new. A panic only affects
// the frame. In a goroutine, it would otherwise stop the server.
func (r *renderer) contents(src string) {
	if r.depth > maxDepth {
		r.problem(fmt.Errorf("too many frames are inside each other, at %s", src))
		return
	}
	defer func() {
		if v := recover(); v != nil {
			n := r.app.failed(r.c, fmt.Errorf("frame %s: %w", src, panicked(v)))
			r.b.Reset()
			r.island = false
			r.pending = nil
			r.write(n)
		}
		r.failed = r.failed || r.c.Status >= 500
		if r.mode == exporting && r.c.Status >= 400 && r.err == nil {
			r.err = fmt.Errorf("the status of frame %s is %d", src, r.c.Status)
		}
	}()
	r.write(r.load(src))
}

// load runs the action for a frame, and sets r.c.
func (r *renderer) load(src string) Node {
	native := r.c.native
	ctx := r.c.ctx
	for range 10 {
		path, query := split(src)
		r.c = &Context{Method: http.MethodGet, Path: path, Framed: true, ctx: ctx, rawQuery: query, native: native}
		n := r.app.respond(r.c)
		to := r.c.redirect
		if r.c.whole || to != "" && r.c.external(to) {
			if to == "" {
				to = src
			}
			return r.leave(to)
		}
		if to == "" {
			if unchanged(r.c.Status) {
				return Node{}
			}
			return n
		}
		src = to
	}
	return r.app.failed(r.c, fmt.Errorf("too many redirects in frame %s", src))
}

// leave makes the whole page go to a URL, because a frame in it needs that.
func (r *renderer) leave(url string) Node {
	if path, _ := split(url); r.mode == exporting {
		r.problem(fmt.Errorf("the frame %s goes to %s, which a static file cannot do", r.c.Path, url))
	} else if own, _ := split(r.url); unescape(path) == unescape(own) {
		return r.app.failed(r.c, fmt.Errorf("the frame %s goes to %s, which is the page that it is in", r.c.Path, url))
	} else {
		r.location = url
	}
	return Node{}
}

// page returns the start of an HTML document, up to where pending frames go.
func (r *renderer) page(state, src string, write func()) string {
	*r.ids++
	id := strconv.Itoa(*r.ids)
	write()
	r.stylesOf(r.assets.runtime)
	r.checkStyles()
	body := r.b.String()
	r.b.Reset()
	lang := ""
	if r.app.Lang != "" {
		lang = ` lang="` + html.EscapeString(r.app.Lang) + `"`
	}
	title := r.c.Title
	if title == "" {
		title = r.app.Title
	}
	r.b.WriteString("<!doctype html>\n<html" + lang + `><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>` + html.EscapeString(title) + "</title>")
	// They are first, so that Head can have styles that change them.
	for _, url := range r.styleURLs() {
		r.b.WriteString(`<link rel="stylesheet" data-sheet href="` + html.EscapeString(url) + `">`)
	}
	for _, n := range r.app.Head {
		r.write(n)
	}
	if len(r.c.Head) > 0 {
		r.b.WriteString(mark("p"))
		for _, n := range r.c.Head {
			if err := checkHead(n, false); err != nil {
				r.problem(err)
				continue
			}
			r.write(n)
		}
		r.b.WriteString(endMark)
	}
	// The runtime must be the same for all pages, or navigation loads the page fully.
	r.preload(r.assets.runtime)
	for _, path := range r.preloads {
		if path != r.assets.runtime.File {
			r.b.WriteString(`<link rel="modulepreload" href="` + html.EscapeString(r.assets.path+path) + `">`)
		}
	}
	// With async, islands work before slow frames arrive.
	later := ""
	if s := r.assets.laterStyles(); s != "" {
		later = ` data-sheets="` + html.EscapeString(s) + `"`
	}
	r.b.WriteString(`<script type="module" async data-app` + later + ` src="` + html.EscapeString(r.assets.path+r.assets.runtime.File) + `"></script></head><body>`)
	r.b.WriteString(mark("f", state, id, "", src) + body + endMark + "<template data-end></template>")
	return r.b.String()
}

// checkHead returns an error if a node cannot be in Context.Head. A browser would end the
// head at most elements, and what follows would be in the body.
func checkHead(n Node, noscript bool) error {
	switch {
	case n.component != nil || n.frame != nil || n.slot != nil || n.tag == textTag:
		return errors.New("Context.Head can only have elements")
	case n.tag == htmlTag:
		return nil
	case n.tag == "":
		for _, kid := range n.kids {
			if err := checkHead(kid, noscript); err != nil {
				return err
			}
		}
		return nil
	}
	switch n.tag {
	case "title":
		return errors.New("Context.Head cannot have a <title>; set Context.Title instead")
	case "noscript":
		return checkHead(Node{kids: n.kids}, true)
	case "meta":
		for _, a := range n.attrs {
			if !noscript && strings.EqualFold(a.name, "http-equiv") && strings.EqualFold(a.value, "refresh") {
				return errors.New("a <meta> that refreshes the page must be in a <noscript>, because browsers do so even after the user has left the page; use an island as well")
			}
		}
	case "link", "style", "script":
	default:
		return fmt.Errorf("Context.Head cannot have a <%s>", n.tag)
	}
	return nil
}

const pageEnd = "</body></html>\n"

// Exported is an HTML page for a static file.
type Exported struct {
	HTML   string
	Status int
	// Redirect is set if the page only redirects to another.
	Redirect string
	// Lazy has the sources of frames that the browser loads once they are visible.
	Lazy []string
}

// Export renders a page as a static file. Package build uses it.
func (a *App) Export(assets *Assets, src string) (*Exported, error) {
	path, query := split(src)
	c := &Context{Method: http.MethodGet, Path: path, ctx: context.Background(), rawQuery: query, native: request{header: http.Header{}}}
	r := &renderer{app: a, assets: assets, development: true, mode: exporting, c: c, ids: new(int)}
	page := a.respond(c)
	if c.redirect != "" {
		return &Exported{Redirect: c.redirect, Status: http.StatusSeeOther}, nil
	}
	text := r.page("ok", src, func() { r.write(a.layout(c, r.marked(page))) }) + pageEnd
	return &Exported{HTML: text, Status: c.Status, Lazy: r.lazy}, r.err
}

// ExportShell renders a page without content, for an app that runs in the browser.
// The browser shows loading until the route for the page's URL has responded.
func (a *App) ExportShell(assets *Assets, loading Node) (string, error) {
	c := &Context{ctx: context.Background()}
	r := &renderer{app: a, assets: assets, development: true, mode: exporting, c: c, ids: new(int)}
	text := r.page("load", "", func() { r.write(loading) }) + pageEnd
	return text, r.err
}

// marked returns the page's content with a mark around it, so that a frame can use
// a whole page as its source.
func (r *renderer) marked(page Node) Node {
	return Node{component: &component{start: func(in *instance) {
		in.render = func() Node { return Node{} }
		r.b.WriteString(mark("c"))
		r.write(page)
		r.b.WriteString(endMark)
	}}}
}
