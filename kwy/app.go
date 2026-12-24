package kwy

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"pkg.termer.net/esgo/weburl"
)

// Action responds to a request with content. It can load data first.
//
//js:async
type Action func(c *Context) (Node, error)

// App is a set of routes. It runs on a server with Handler, in a browser with
// Run, and can be exported as static files with package build.
type App struct {
	// Title is the title of pages that do not set one.
	Title string
	// Lang is the language of the pages, such as en.
	Lang string
	// Head has elements to put in the head of each HTML page.
	Head []Node
	// Layout, if set, returns what is around the content of each page. Frames do
	// not have it.
	Layout func(c *Context, page Node) Node
	// NotFound responds if there is no route for the path. The status is already
	// 404.
	NotFound Action
	// Failed returns the content to show if an action returned an error. The
	// default does not mention what the error is.
	Failed func(c *Context, err error) Node
	// OnError is called with each error from an action or from rendering. The
	// default logs it. On a server, it can be called by several goroutines at once.
	OnError func(err error)

	routes []*route
}

type route struct {
	method, pattern string
	segments        []string
	action          Action
	inside          string // pattern of the page that has the frame
}

// Get adds a route for pages and frames. A pattern is a path, in which {name}
// matches one segment, and {name...} at the end matches the rest of the path. If several
// patterns match, the most specific one is used. A slash at the end of the path
// makes no difference.
func (a *App) Get(pattern string, f Action, options ...RouteOption) {
	a.handle(http.MethodGet, pattern, f, options)
}

// Post adds a route for forms with method="post". It should respond with
// Redirect, or with content that shows what is wrong.
func (a *App) Post(pattern string, f Action, options ...RouteOption) {
	a.handle(http.MethodPost, pattern, f, options)
}

// Form adds the same action with Get and with Post, which is all that it does. The
// action shows a form, handles it, and shows it again if something is wrong. See
// package form.
func (a *App) Form(pattern string, f Action, options ...RouteOption) {
	a.Get(pattern, f, options...)
	a.Post(pattern, f, options...)
}

// RouteOption changes a route.
type RouteOption func(r *route)

// Inside says which page has the frame that a route is for. If a browser opens the
// frame's URL as a page, or sends a form to it without JavaScript, that page is shown
// with the response in its frame. The parameters in the page's pattern must also be in
// the route's.
func Inside(page string) RouteOption {
	return func(r *route) {
		for _, segment := range segments(page) {
			if rank(segment) != 0 && !slices.Contains(r.segments, segment) {
				panic("kwy: " + r.pattern + " does not have " + segment + ", which " + page + " needs")
			}
		}
		r.inside = page
	}
}

// page returns the path of the page that has the frame of a route.
func (r *route) page(params map[string]string) string {
	path := ""
	for _, segment := range segments(r.inside) {
		switch rank(segment) {
		case 0:
			path += "/" + segment
		case 1:
			path += "/" + weburl.EscapeComponent(params[strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")])
		case 2:
			for _, part := range strings.Split(params[strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "...}")], "/") {
				path += "/" + weburl.EscapeComponent(part)
			}
		}
	}
	if path == "" {
		return "/"
	}
	return path
}

func (a *App) handle(method, pattern string, f Action, options []RouteOption) {
	if !strings.HasPrefix(pattern, "/") {
		panic("kwy: a pattern must start with a slash: " + pattern)
	}
	r := &route{method: method, pattern: pattern, segments: segments(pattern), action: f}
	r.check()
	for _, o := range options {
		o(r)
	}
	for _, old := range a.routes {
		if old.method == method && shape(old.segments) == shape(r.segments) {
			panic("kwy: " + pattern + " matches the same paths as " + old.pattern)
		}
	}
	a.routes = append(a.routes, r)
}

// check panics if the pattern has a mistake that would make it match other paths than
// it seems to. http.ServeMux does not accept these either.
func (r *route) check() {
	var names []string
	for i, segment := range r.segments {
		if !strings.Contains(segment, "{") {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")
		if len(name) != len(segment)-2 {
			panic("kwy: a parameter must be a whole segment, such as {name}, in " + r.pattern)
		}
		if rest, ok := strings.CutSuffix(name, "..."); ok {
			if i < len(r.segments)-1 {
				panic("kwy: " + segment + " must be at the end of " + r.pattern)
			}
			name = rest
		}
		if name == "" || strings.ContainsAny(name, "{}.$") {
			panic("kwy: " + segment + " is not a valid parameter in " + r.pattern)
		}
		if slices.Contains(names, name) {
			panic("kwy: " + r.pattern + " has two parameters with the name " + name)
		}
		names = append(names, name)
	}
}

func segments(path string) []string {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

// rank is lower for segments of a pattern that are more specific.
func rank(segment string) int {
	switch {
	case !strings.HasPrefix(segment, "{"):
		return 0
	case !strings.HasSuffix(segment, "...}"):
		return 1
	}
	return 2
}

// shape returns a pattern without the names of its parameters.
func shape(segments []string) string {
	s := ""
	for _, segment := range segments {
		switch rank(segment) {
		case 0:
			s += "/" + segment
		case 1:
			s += "/{}"
		case 2:
			s += "/{...}"
		}
	}
	return s
}

// matches reports whether r is for a path, whose segments are decoded.
func (r *route) matches(path []string) bool {
	for i, segment := range r.segments {
		kind := rank(segment)
		if kind == 2 {
			return true
		}
		if i >= len(path) || kind == 0 && segment != path[i] {
			return false
		}
	}
	return len(path) == len(r.segments)
}

// params returns the parameters of a path that r matches.
func (r *route) params(path []string) map[string]string {
	params := map[string]string{}
	for i, segment := range r.segments {
		switch rank(segment) {
		case 1:
			params[strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "}")] = path[i]
		case 2:
			params[strings.TrimSuffix(strings.TrimPrefix(segment, "{"), "...}")] = strings.Join(path[min(i, len(path)):], "/")
		}
	}
	return params
}

// moreSpecific reports whether r is better than old for a path that both match.
func (r *route) moreSpecific(old *route) bool {
	for i, segment := range r.segments {
		if i >= len(old.segments) {
			return rank(segment) != 2 // {name...} matched nothing
		}
		if a, b := rank(segment), rank(old.segments[i]); a != b {
			return a < b
		}
	}
	return len(r.segments) < len(old.segments)
}

func (a *App) find(method, path string) (best *route, params map[string]string) {
	parts := segments(path)
	for i, part := range parts {
		parts[i] = unescape(part)
	}
	for _, r := range a.routes {
		if r.method == method && r.matches(parts) && (best == nil || r.moreSpecific(best)) {
			best = r
		}
	}
	if best == nil {
		return nil, nil
	}
	return best, best.params(parts)
}

// methods returns the methods that have a route for a path.
func (a *App) methods(path string) []string {
	var out []string
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		if r, _ := a.find(method, path); r != nil {
			out = append(out, method)
		}
	}
	return out
}

// Context is a request for a page or frame.
type Context struct {
	// Method is GET or POST.
	Method string
	// Path is the path of the URL.
	Path string
	// Title is the title of the page. An action can change it.
	Title string
	// Head has elements for the head of this page, after those of App.Head. An action or the
	// layout can add some: meta, link, style, script, and noscript. They are replaced when
	// the user goes to another page. For styles, package css is better, because pages wait
	// for its sheets. For a frame, this does nothing.
	Head []Node
	// Status is the HTTP status of the response. An action can change it. With 204,
	// what is on the page stays, and so does what was typed into a form that was sent.
	// 205 is the same, but empties the form.
	Status int
	// Framed is set if the content is for a frame, and not for a page.
	Framed bool

	ctx      context.Context
	params   map[string]string
	rawQuery string // the query as it was sent
	form     values
	redirect string
	whole    bool // see WholePage
	native   request
}

// Context is canceled when the content is no longer needed.
func (c *Context) Context() context.Context { return c.ctx }

// URL returns the path and query of the URL, as they were sent.
func (c *Context) URL() string {
	if c.rawQuery != "" {
		return c.Path + "?" + c.rawQuery
	}
	return c.Path
}

// Param returns a parameter from the route's pattern.
func (c *Context) Param(name string) string { return c.params[name] }

// Query returns the first value of a parameter in the URL's query, or an empty
// string.
func (c *Context) Query(name string) string { return weburl.ParseSearch(c.rawQuery).Get(name) }

// Form returns the first value of a field in the form that was submitted, or an
// empty string.
func (c *Context) Form(name string) string { return c.form.get(name) }

// Redirect makes the response a redirect to a URL. The action's content is not used.
// If the URL is on another site, it replaces the whole page, also from a frame.
func (c *Context) Redirect(url string) { c.redirect = url }

// WholePage makes the response replace the whole page, even if it was requested for a
// frame. This is also so for a Redirect. For example, the content of a frame can need
// a user who signs in first. Without a frame, it does nothing.
func (c *Context) WholePage() { c.whole = true }

// unchanged reports whether a status means that what is on the page stays.
func unchanged(status int) bool {
	return status == http.StatusNoContent || status == http.StatusResetContent
}

// respond runs the action for a request. The content does not have the Layout.
func (a *App) respond(c *Context) (n Node) {
	defer func() {
		if v := recover(); v != nil {
			n = a.failed(c, panicked(v))
		}
	}()
	r, params := a.find(c.Method, c.Path)
	c.params = params
	action := a.NotFound
	c.Status = http.StatusOK
	if r != nil {
		action = r.action
	} else if len(a.methods(c.Path)) > 0 {
		c.Status = http.StatusMethodNotAllowed
		return H1(Text("Method not allowed"))
	} else {
		c.Status = http.StatusNotFound
		if action == nil {
			return H1(Text("Not found"))
		}
	}
	n, err := action(c)
	if err != nil {
		return a.failed(c, err)
	}
	return n
}

func (a *App) failed(c *Context, err error) Node {
	c.redirect = ""
	c.whole = false
	c.Head = nil
	c.Status = http.StatusInternalServerError
	a.report(err)
	if a.Failed != nil {
		return a.Failed(c, err)
	}
	return P(Text("Something went wrong."))
}

func (a *App) report(err error) {
	if a.OnError != nil {
		a.OnError(err)
	} else {
		logError(err)
	}
}

func (a *App) layout(c *Context, page Node) (n Node) {
	defer func() {
		if v := recover(); v != nil {
			n = a.failed(c, panicked(v))
		}
	}()
	if a.Layout == nil {
		return page
	}
	return a.Layout(c, page)
}

// unescape decodes a part of a path. If that is not possible, it returns the part.
func unescape(s string) string {
	if out, err := weburl.UnescapeComponent(s); err == nil {
		return out
	}
	return s
}

// split separates a URL without an origin into its path and query.
func split(src string) (path, query string) {
	src, _, _ = strings.Cut(src, "#")
	path, query, _ = strings.Cut(src, "?")
	return path, query
}
