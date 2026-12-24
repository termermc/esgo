//go:build !js

package kwy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/iotest"

	"pkg.termer.net/kwy/dom"
)

func testAssets(t *testing.T) *Assets {
	t.Helper()
	a, err := LoadAssets(fstest.MapFS{"run.js": {Data: []byte("run")}}, []byte(`{"path":"/js/","runtime":{"file":"run.js","imports":["shared.js"]},"islands":{
		"pkg.termer.net/kwy.box":{"file":"box.js","id":"box_1","imports":["shared.js"]},"pkg.termer.net/kwy.twice":{"file":"twice.js","id":"twice_1"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

type boxProps struct {
	Text string `json:"text"`
}

func box(h *Handle[boxProps]) Render {
	return func() Node {
		return Div(On("click", func(context.Context, dom.Event) {}), Text(h.Props().Text), h.Children())
	}
}

func unknown(h *Handle[boxProps]) Render { return func() Node { return Node{} } }

func twice(h *Handle[boxProps]) Render {
	return func() Node { return Group(h.Children(), h.Children()) }
}

func get(t *testing.T, h http.Handler, path string, change func(*http.Request)) *http.Response {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	if change != nil {
		change(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func body(r *http.Response) string {
	data, _ := io.ReadAll(r.Body)
	return string(data)
}

func TestRoutes(t *testing.T) {
	a := &App{}
	for _, p := range []string{"/", "/a", "/a/{id}", "/a/new", "/a/{id}/edit", "/a/{rest...}", "/files/{path...}"} {
		a.Get(p, func(c *Context) (Node, error) {
			return Text(p + " " + c.Param("id") + c.Param("path") + c.Param("rest") + " " + c.Query("q")), nil
		})
	}
	h := a.Handler(Options{Assets: testAssets(t)})
	for path, want := range map[string]string{
		"/": "/  ", "/a/": "/a  ", "/a/new": "/a/new  ", "/a/7?q=x%20y": "/a/{id} 7 x y", "/a/8?q=x;y&q=z": "/a/{id} 8 x;y", "/a/b%2Fc": "/a/{id} b/c ",
		"/a/7/edit": "/a/{id}/edit 7 ", "/a/7/other": "/a/{rest...} 7/other ", "/files/x/y%20z": "/files/{path...} x/y z ", "/files": "/files/{path...}  ",
	} {
		res := get(t, h, path, func(r *http.Request) { r.Header.Set(requestHeader, "frame") })
		if got := body(res); got != want || res.StatusCode != 200 {
			t.Errorf("%s: got %d %q, want %q", path, res.StatusCode, got, want)
		}
	}
	if res := get(t, h, "/b", nil); res.StatusCode != 404 || !strings.Contains(body(res), "Not found") {
		t.Errorf("unknown path: status %d", res.StatusCode)
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("no panic for two equal patterns")
			}
		}()
		a.Get("/a/{other}", nil)
	}()
}

func TestMistakes(t *testing.T) {
	for name, test := range map[string]struct {
		page Node
		want string
	}{
		"handler":    {Button(On("click", nil)), "not in an island"},
		"ref":        {Button(Ref(func(dom.Element) {})), "not in an island"},
		"slot":       {Island(box, boxProps{}, Button(On("click", nil))), "not in an island"},
		"unknown":    {Island(unknown, boxProps{}), "no browser code"},
		"twice":      {Island(twice, boxProps{}, Text("x")), "more than once"},
		"frame":      {Frame("https://example.com/"), "must be a path"},
		"other host": {Frame("//example.com/"), "must be a path"},
		"loop":       {Frame("/"), "too many frames"},
		"attribute":  {Div(Attr(`x onclick="y"`, "")), "not a valid attribute"},
		"javascript": {A(Href("javascript:alert(1)")), "runs a script"},
		"element":    {El("a b"), "not a valid element"},
		"script":     {El("script", Text("'</script>'")), "end tag"},
	} {
		t.Run(name, func(t *testing.T) {
			var reported []error
			a := &App{OnError: func(err error) { reported = append(reported, err) }}
			a.Get("/", func(c *Context) (Node, error) { return test.page, nil })
			res := get(t, a.Handler(Options{Assets: testAssets(t), Development: true}), "/", nil)
			if text := body(res); res.StatusCode != 500 || !strings.Contains(text, test.want) {
				t.Errorf("development: got %d %s", res.StatusCode, text)
			}
			reported = nil
			res = get(t, a.Handler(Options{Assets: testAssets(t)}), "/", nil)
			if res.StatusCode != 200 || len(reported) == 0 || !strings.Contains(reported[0].Error(), test.want) {
				t.Errorf("production: got %d, reported %v", res.StatusCode, reported)
			}
		})
	}
}

func TestIslandHTML(t *testing.T) {
	a := &App{Title: "<T>"}
	a.Get("/", func(c *Context) (Node, error) {
		return Island(box, boxProps{"--><script>"}, Key("a b"), Text("kid"), Island(box, boxProps{"in"}, WhenIdle)), nil
	})
	text := body(get(t, a.Handler(Options{Assets: testAssets(t), Development: true}), "/", nil))
	for _, want := range []string{
		`<title>&lt;T&gt;</title>`,
		`<link rel="modulepreload" href="/js/box.js"><link rel="modulepreload" href="/js/shared.js"><script type="module" async data-app data-sheets="`,
		` src="/js/run.js">`,
		`<!--[i now /js/box.js box_1 a%20b {"text":"--\u003e\u003cscript\u003e"}--><div>--&gt;&lt;script&gt;<!--[s-->kid<!--[i idle /js/box.js box_1  {"text":"in"}--><div>in</div><!--]--><!--]--></div><!--]-->`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %s in\n%s", want, text)
		}
	}
}

func unsafe(h *Handle[boxProps]) Render {
	return func() Node { return UnsafeHTML(h.Props().Text) }
}

func TestUnsafeHTML(t *testing.T) {
	html := ""
	a := &App{OnError: func(error) {}}
	a.Get("/", func(c *Context) (Node, error) { return P(UnsafeHTML(html)), nil })
	a.Get("/island", func(c *Context) (Node, error) {
		return Island(box, boxProps{}, Component(unsafe, boxProps{Text: html})), nil
	})
	a.Get("/inside", func(c *Context) (Node, error) { return Island(unsafeBox, boxProps{Text: html}), nil })
	assets := testAssets(t)
	assets.islands["pkg.termer.net/kwy.unsafeBox"] = assetFile{File: "t.js", ID: "t_1"}
	frame := func(r *http.Request) { r.Header.Set(requestHeader, "frame") }
	for _, development := range []bool{false, true} {
		h := a.Handler(Options{Assets: assets, Development: development})
		html = "<b title='x'>a &amp; b</b><!-- c -->"
		if got, want := body(get(t, h, "/", frame)), "<p>"+html+"</p>"; got != want {
			t.Errorf("got %q, want %q", got, want)
		}
		if got := body(get(t, h, "/inside", frame)); !strings.Contains(got, "<div><!--[h-->"+html+"<!--]--></div>") {
			t.Errorf("in an island: %q", got)
		}
		if got := body(get(t, h, "/island", frame)); !strings.Contains(got, "<!--[s-->"+html+"<!--]-->") {
			t.Errorf("in children of an island: %q", got)
		}
		for _, html = range []string{"<i>x</i><!--]-->", "<i>x</i><!--[s-->"} {
			res := get(t, h, "/", frame)
			if got := body(res); strings.Contains(got, "<i>") || (res.StatusCode == 500) != development {
				t.Errorf("%q: status %d, %q", html, res.StatusCode, got)
			}
		}
	}
}

func unsafeBox(h *Handle[boxProps]) Render {
	return func() Node { return Div(UnsafeHTML(h.Props().Text)) }
}

func TestFrames(t *testing.T) {
	var mu sync.Mutex
	var reported []error
	a := &App{OnError: func(err error) {
		mu.Lock()
		defer mu.Unlock()
		reported = append(reported, err)
	}}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(Frame("/ok?n=1"), Frame("/slow", Fallback(Text("wait")))), nil
	})
	a.Get("/ok", func(c *Context) (Node, error) { return Text("ok" + c.Query("n")), nil })
	a.Get("/slow", func(c *Context) (Node, error) {
		return Group(Text("slow"), Frame("/broken", Fallback(Text("…"))), Frame("/panic", Fallback(Text("…"))), Frame("/moved")), nil
	})
	a.Get("/broken", func(c *Context) (Node, error) { return Node{}, errors.New("secret") })
	a.Get("/panic", func(c *Context) (Node, error) {
		return Component(func(h *Handle[boxProps]) Render { panic("secret") }, boxProps{}), nil
	})
	a.Get("/moved", func(c *Context) (Node, error) { c.Redirect("/ok?n=2"); return Node{}, nil })
	h := a.Handler(Options{Assets: testAssets(t)})

	text := body(get(t, h, "/", nil))
	page, later, _ := strings.Cut(text, "<template data-end></template>")
	if !strings.Contains(page, "ok1<!--]-->") || !strings.Contains(page, "wait<!--]-->") || strings.Contains(page, "slow<") {
		t.Errorf("page: %s", page)
	}
	if strings.Count(later, "<template data-frame=") != 3 || strings.Count(later, "<p>Something went wrong.</p>") != 1 || !strings.Contains(later, "ok2") || !strings.HasSuffix(later, "</html>\n") {
		t.Errorf("later: %s", later)
	}
	if strings.Contains(text, "secret") || len(reported) != 2 || !strings.Contains(reported[0].Error()+reported[1].Error(), "a component failed: panic: secret") {
		t.Errorf("errors: %v", reported)
	}

	partial := body(get(t, h, "/", func(r *http.Request) { r.Header.Set(requestHeader, "page") }))
	if strings.Contains(partial, "data-frame") || !strings.Contains(partial, "[f load") {
		t.Errorf("partial: %s", partial)
	}
	exported, err := a.Export(testAssets(t), "/")
	if err == nil || !strings.Contains(err.Error(), "the status of frame /broken is 500") {
		t.Errorf("exporting with a broken frame: %v", err)
	}
	if strings.Contains(exported.HTML, "wait<") || !strings.Contains(exported.HTML, "slow") {
		t.Errorf("exported: %v %v", exported, err)
	}
}

func TestRequests(t *testing.T) {
	a := &App{}
	posted := 0
	a.Post("/", func(c *Context) (Node, error) {
		posted++
		if c.Form("a") != "1&2" {
			t.Errorf("form: %q", c.Form("a"))
		}
		c.Redirect("/done")
		return Node{}, nil
	})
	h := a.Handler(Options{Assets: testAssets(t)})
	post := func(site string) int {
		r := httptest.NewRequest("POST", "/", strings.NewReader("a=1%262"))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if got := post("same-origin"); got != 303 {
		t.Errorf("own form: %d", got)
	}
	if got := post("cross-site"); got != 403 || posted != 1 {
		t.Errorf("form of another site: %d, posted %d times", got, posted)
	}
	if res := get(t, h, "/", func(r *http.Request) { r.Method = "PUT" }); res.StatusCode != 405 {
		t.Errorf("PUT: %d", res.StatusCode)
	}
	if res := get(t, h, "/js/run.js", nil); body(res) != "run" || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("asset: %v", res.Header)
	}
	if res := get(t, h, "/js/", nil); res.StatusCode != 404 {
		t.Errorf("list of assets: %d", res.StatusCode)
	}
}

func TestScriptURLs(t *testing.T) {
	for url, want := range map[string]bool{
		"javascript:alert(1)":              true,
		" \x00\x1fJavaScript:alert(1)":     true,
		"java\tscr\nipt\r:alert(1)":        true,
		"":                                 false,
		"javascript":                       false,
		"/javascript:":                     false,
		"java script:":                     false,
		"javascript-guide":                 false,
		"https://example.com/?javascript:": false,
		"tel:123":                          false,
		"blob:x":                           false,
	} {
		if got := isScript(url); got != want {
			t.Errorf("%q: got %t", url, got)
		}
	}
	const bad = "javascript:x"
	var reported []error
	a := &App{OnError: func(err error) { reported = append(reported, err) }}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(El("a", Attr("HREF", bad)), El("iframe", Attr("src", bad)), El("form", Attr("action", bad)), El("button", Attr("formaction", bad)),
			El("use", Attr("xlink:href", bad)), El("object", Attr("data", bad)), El("p", Attr("data", "ok"+bad), Attr("title", "javascript:fine"))), nil
	})
	text := body(get(t, a.Handler(Options{Assets: testAssets(t)}), "/", nil))
	if len(reported) != 6 || strings.Contains(text, `"`+bad) || !strings.Contains(text, `title="javascript:fine"`) {
		t.Errorf("reported %v in %s", reported, text)
	}
}

func TestCacheControl(t *testing.T) {
	a := &App{OnError: func(error) {}}
	public := func(c *Context) { c.Header().Set("Cache-Control", "public, max-age=60") }
	a.Get("/", func(c *Context) (Node, error) { return Text("x"), nil })
	a.Get("/public", func(c *Context) (Node, error) { public(c); return Text("x"), nil })
	a.Get("/fails", func(c *Context) (Node, error) { public(c); return Node{}, errors.New("no") })
	a.Get("/frame", func(c *Context) (Node, error) { public(c); return Div(Frame("/nested")), nil })
	a.Get("/nested", func(c *Context) (Node, error) { return Frame("/panics"), nil })
	a.Get("/panics", func(c *Context) (Node, error) { panic("no") })
	a.Get("/old", func(c *Context) (Node, error) { c.Redirect("/"); return Node{}, nil })
	h := a.Handler(Options{Assets: testAssets(t)})
	for path, want := range map[string]string{
		"/": "private, no-cache", "/public": "public, max-age=60", "/fails": "no-store", "/frame": "no-store", "/old": "no-store", "/missing": "no-store",
	} {
		if got := get(t, h, path, nil).Header.Get("Cache-Control"); got != want {
			t.Errorf("%s: got %q", path, got)
		}
	}
	if got := get(t, h, "/", func(r *http.Request) { r.Method = "PUT" }).Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("PUT: got %q", got)
	}
	if got := get(t, h, "/", func(r *http.Request) { r.Header.Set("X-Partial", "frame") }).Header.Get("Cache-Control"); got != "private, no-cache" {
		t.Errorf("frame: got %q", got)
	}
}

func TestPanics(t *testing.T) {
	fails := func(h *Handle[boxProps]) Render { panic("setup") }
	rendering := func(h *Handle[boxProps]) Render { return func() Node { panic(errors.New("render")) } }
	var reported []string
	a := &App{OnError: func(err error) { reported = append(reported, err.Error()) }}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(Text("before "), Component(fails, boxProps{}), Component(rendering, boxProps{}), Text("after")), nil
	})
	a.Get("/action", func(c *Context) (Node, error) { panic("action") })
	a.Get("/layout", func(c *Context) (Node, error) { return Text("x"), nil })
	a.Layout = func(c *Context, page Node) Node {
		if c.Path == "/layout" {
			panic("layout")
		}
		return Main(page)
	}
	h := a.Handler(Options{Assets: testAssets(t)})
	for _, test := range []struct {
		path, want, reports string
		status              int
	}{
		{"/", "<main><!--[c-->before after<!--]--></main>", "setup render", 200},
		{"/action", "<main><!--[c--><p>Something went wrong.</p><!--]--></main>", "action", 500},
		{"/layout", "<p>Something went wrong.</p>", "layout", 500},
	} {
		reported = nil
		res := get(t, h, test.path, nil)
		if text := body(res); res.StatusCode != test.status || !strings.Contains(text, test.want) || res.Header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s: %d %v %s", test.path, res.StatusCode, res.Header, text)
		}
		for i, want := range strings.Fields(test.reports) {
			if i >= len(reported) || !strings.Contains(reported[i], "panic: "+want) || !strings.Contains(reported[i], "kwy_test.go") {
				t.Errorf("%s: reported %q", test.path, reported)
			}
		}
	}
	if res := get(t, a.Handler(Options{Assets: testAssets(t), Development: true}), "/", nil); res.StatusCode != 500 {
		t.Errorf("development: %d", res.StatusCode)
	}
}

func TestPatterns(t *testing.T) {
	for _, pattern := range []string{"/a/{x...}/b", "/{}", "/{...}", "/{x}/{x}", "/{x}/{x...}", "/a{x}", "/{x", "/{x}y", "/a/{$}", "a"} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("no panic for %s", pattern)
				}
			}()
			(&App{}).Get(pattern, nil)
		}()
	}
	(&App{}).Get("/a/{x}/{y...}", nil)
}

func TestMethodNotAllowed(t *testing.T) {
	a := &App{}
	ok := func(c *Context) (Node, error) { return Text("ok"), nil }
	a.Get("/get", ok)
	a.Post("/post/{x}", ok)
	h := a.Handler(Options{Assets: testAssets(t)})
	for _, test := range []struct {
		method, path string
		status       int
		allow        string
	}{
		{"POST", "/get", 405, "GET, HEAD"},
		{"GET", "/post/1", 405, "POST"},
		{"HEAD", "/get", 200, ""},
		{"GET", "/none", 404, ""},
		{"POST", "/none", 404, ""},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(test.method, test.path, nil))
		if w.Code != test.status || w.Header().Get("Allow") != test.allow {
			t.Errorf("%s %s: status %d, Allow %q", test.method, test.path, w.Code, w.Header().Get("Allow"))
		}
	}
}

func TestHead(t *testing.T) {
	var head []Node
	a := &App{OnError: func(error) {}, Head: []Node{El("meta", Attr("name", "all"))}}
	a.Get("/", func(c *Context) (Node, error) { c.Head = head; return Text("page"), nil })
	a.Get("/fails", func(c *Context) (Node, error) { c.Head = head; return Node{}, errors.New("no") })
	refresh := El("meta", Attr("http-equiv", "Refresh"), Attr("content", "3"))
	for _, development := range []bool{false, true} {
		h := a.Handler(Options{Assets: testAssets(t), Development: development})
		head = nil
		if got := body(get(t, h, "/", nil)); strings.Contains(got, "<!--[p") {
			t.Errorf("marks without elements: %s", got)
		}
		head = []Node{Group(El("meta", Attr("name", "own")), Node{}), El("noscript", refresh), El("script", Attr("type", "application/ld+json"), Text(`{"a":1}`))}
		want := `<meta name="all"><!--[p--><meta name="own"><noscript><meta http-equiv="Refresh" content="3"></noscript><script type="application/ld+json">{"a":1}</script><!--]-->`
		if got := body(get(t, h, "/", nil)); !strings.Contains(got, want) {
			t.Errorf("got %s", got)
		}
		if got := body(get(t, h, "/fails", nil)); strings.Contains(got, "own") {
			t.Errorf("the page of an error has the head: %s", got)
		}
		if got := body(get(t, h, "/", func(r *http.Request) { r.Header.Set(requestHeader, "frame") })); got != "page" {
			t.Errorf("frame: %s", got)
		}
		for _, n := range []Node{refresh, Text("x"), El("title", Text("x")), Div(), Group(El("noscript", Img())), Frame("/"), Component(box, boxProps{})} {
			head = []Node{n}
			res := get(t, h, "/", nil)
			if got := body(res); (res.StatusCode == 500) != development || !development && !strings.Contains(got, "<!--[p--><!--]-->") {
				t.Errorf("%v: status %d, %s", n.tag, res.StatusCode, got)
			}
		}
	}
}

func TestTrustedOrigins(t *testing.T) {
	a := &App{}
	a.Post("/", func(c *Context) (Node, error) { return Text("sent"), nil })
	h := a.Handler(Options{Assets: testAssets(t), TrustedOrigins: []string{"https://site.example"}})
	for origin, want := range map[string]int{"https://site.example": 200, "http://site.example": 403, "https://other.example": 403, "http://example.com": 200} {
		req := httptest.NewRequest("POST", "/", nil) // to example.com
		req.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Errorf("%s: status %d, want %d", origin, w.Code, want)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("no panic for an origin with a path")
		}
	}()
	a.Handler(Options{Assets: testAssets(t), TrustedOrigins: []string{"https://site.example/x"}})
}

func TestMaxForm(t *testing.T) {
	a := &App{}
	a.Post("/", func(c *Context) (Node, error) { return Text(c.Form("t")), nil })
	urlencoded := func(n int) (string, string) {
		return "application/x-www-form-urlencoded", "t=" + strings.Repeat("x", n)
	}
	multipart := func(n int) (string, string) {
		return "multipart/form-data; boundary=B", "--B\r\nContent-Disposition: form-data; name=\"f\"; filename=\"f\"\r\n\r\n" + strings.Repeat("x", n) + "\r\n--B--\r\n"
	}
	for _, test := range []struct {
		body   func(int) (string, string)
		size   int
		max    int64
		status int
	}{
		{urlencoded, 100, 1000, 200},
		{urlencoded, 1001, 1000, 413},
		{multipart, 100, 1000, 200},
		{multipart, 1001, 1000, 413},
		{multipart, 9 << 20, 0, 200},
		{multipart, 10 << 20, 0, 413},
		{urlencoded, 11 << 20, 20 << 20, 200},
	} {
		kind, body := test.body(test.size)
		req := httptest.NewRequest("POST", "/", strings.NewReader(body))
		req.Header.Set("Content-Type", kind)
		w := httptest.NewRecorder()
		a.Handler(Options{Assets: testAssets(t), MaxForm: test.max}).ServeHTTP(w, req)
		if w.Code != test.status {
			t.Errorf("%s with %d bytes, at most %d: status %d", kind, test.size, test.max, w.Code)
		}
		if req.MultipartForm != nil {
			req.MultipartForm.RemoveAll()
		}
	}
}

func TestPanicKeepsError(t *testing.T) {
	sentinel := errors.New("sentinel")
	var got error
	a := &App{OnError: func(err error) { got = err }}
	a.Get("/", func(c *Context) (Node, error) { panic(sentinel) })
	a.Handler(Options{Assets: testAssets(t)}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if !errors.Is(got, sentinel) {
		t.Errorf("got %v", got)
	}
}

func TestURL(t *testing.T) {
	var got []string
	a := &App{}
	a.Get("/", func(c *Context) (Node, error) { return Frame("/frame?z=1&a=2&b=x+y~*"), nil })
	a.Get("/frame", func(c *Context) (Node, error) { got = append(got, c.URL()); return Node{}, nil })
	h := a.Handler(Options{Assets: testAssets(t)})
	for _, path := range []string{"/", "/frame?z=1&a=2&b=x+y~*"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", path, nil))
	}
	if len(got) != 2 || got[0] != "/frame?z=1&a=2&b=x+y~*" || got[1] != got[0] {
		t.Errorf("got %q", got)
	}
}

func TestIncompleteForm(t *testing.T) {
	called := false
	a := &App{}
	a.Post("/", func(c *Context) (Node, error) { called = true; return Text(c.Form("t")), nil })
	h := a.Handler(Options{Assets: testAssets(t)})
	post := func(path string, body io.Reader) int {
		called = false
		req := httptest.NewRequest("POST", path, body)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w.Code
	}
	if code := post("/", io.MultiReader(strings.NewReader("t=1"), iotest.ErrReader(io.ErrUnexpectedEOF))); code != 400 || called {
		t.Errorf("status %d, called %t", code, called)
	}
	if code := post("/?q=100%", strings.NewReader("t=1")); code != 200 || !called {
		t.Errorf("with an invalid query: status %d, called %t", code, called)
	}
}

func TestAbortInLateFrame(t *testing.T) {
	a := &App{}
	a.Get("/", func(c *Context) (Node, error) { return Frame("/late", Fallback(Text("wait"))), nil })
	a.Get("/late", func(c *Context) (Node, error) { panic(http.ErrAbortHandler) })
	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Errorf("recovered %v", v)
		}
	}()
	a.Handler(Options{Assets: testAssets(t)}).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
}

func TestLeaving(t *testing.T) {
	a := &App{OnError: func(error) {}, Layout: func(c *Context, page Node) Node { return Main(page) }}
	redirect := func(to string, whole bool) Action {
		return func(c *Context) (Node, error) {
			if whole {
				c.WholePage()
			}
			c.Redirect(to)
			return Text("unused"), nil
		}
	}
	a.Get("/in", redirect("/login", true))
	a.Get("/plain", redirect("/login", false))
	a.Get("/out", redirect("https://other.example/ü?a=b c", false))
	a.Get("/part", redirect("/login#ü", false))
	a.Get("/whole-part", redirect("/login#a", true))
	a.Get("/own", redirect("http://example.com/login", false)) // the host of httptest
	a.Get("/login", func(c *Context) (Node, error) { c.WholePage(); return Text("login"), nil })
	a.Get("/empty", func(c *Context) (Node, error) { c.Status = 204; return Text("unused"), nil })
	a.Get("/fails", func(c *Context) (Node, error) { return Node{}, errors.New("no") })
	a.Get("/loop", func(c *Context) (Node, error) { return Frame("/to-loop"), nil })
	a.Get("/to-loop", redirect("/loop", true))
	for _, name := range []string{"in", "out", "login", "empty", "fails"} {
		a.Get("/eager-"+name, func(c *Context) (Node, error) { return Frame("/" + name), nil })
		a.Get("/late-"+name, func(c *Context) (Node, error) { return Frame("/"+name, Fallback(Text("wait"))), nil })
	}
	h := a.Handler(Options{Assets: testAssets(t)})
	for _, test := range []struct {
		path, kind       string
		status           int
		location, header string
		whole            bool
		text             string
	}{
		{"/in", "", 303, "/login", "", false, ""},
		{"/in", "page", 303, "/login", "", false, ""},
		{"/in", "frame", 204, "", "/login", false, ""},
		{"/plain", "frame", 303, "/login", "", false, ""},
		{"/part", "", 303, "/login#%c3%bc", "", false, ""},
		{"/part", "page", 204, "", "", false, ""},
		{"/part", "frame", 204, "", "", false, ""},
		{"/whole-part", "page", 204, "", "", false, ""},
		{"/whole-part", "frame", 204, "", "/login#a", false, ""},
		{"/own", "frame", 303, "http://example.com/login", "", false, ""},
		{"/out", "page", 204, "", "https://other.example/%C3%BC?a=b%20c", false, ""},
		{"/login", "frame", 200, "", "", true, "<main>"},
		{"/login", "page", 200, "", "", false, "<main>"},
		{"/empty", "", 204, "", "", false, ""},
		{"/empty", "frame", 204, "", "", false, ""},
		{"/eager-in", "", 303, "/login", "", false, ""},
		{"/eager-in", "frame", 204, "", "/login", false, ""},
		{"/eager-login", "", 303, "/login", "", false, ""},
		{"/eager-fails", "", 200, "", "", false, "<!--[f 500 "},
		{"/eager-empty", "", 200, "", "", false, "<!--[f 204 2  /empty--><!--]-->"},
		{"/late-in", "", 200, "", "", false, `<template data-frame="2" data-location="/login"></template>`},
		{"/late-fails", "", 200, "", "", false, `<template data-frame="2" data-status="500"><p>`},
		{"/late-empty", "", 200, "", "", false, `<template data-frame="2" data-status="204"></template>`},
		{"/loop", "", 200, "", "", false, "<!--[f 500 "},
	} {
		res := get(t, h, test.path, func(r *http.Request) {
			if test.kind != "" {
				r.Header.Set(requestHeader, test.kind)
			}
		})
		text := body(res)
		if res.StatusCode != test.status || res.Header.Get("Location") != test.location || res.Header.Get(locationHeader) != test.header ||
			(res.Header.Get(wholeHeader) != "") != test.whole || !strings.Contains(text, test.text) || strings.Contains(text, "unused") || test.status == 204 && text != "" {
			t.Errorf("%s %s: %d %v %s", test.kind, test.path, res.StatusCode, res.Header, text)
		}
		want := map[string]string{"/part page": "/login#%C3%BC", "/part frame": "/login#%C3%BC", "/whole-part page": "/login#a"}[test.path+" "+test.kind]
		if got := res.Header.Get(redirectHeader); got != want {
			t.Errorf("%s %s: followed to %q, want %q", test.kind, test.path, got, want)
		}
	}
	if _, err := a.Export(testAssets(t), "/eager-in"); err == nil {
		t.Error("exported a page that goes to another")
	}

	c := &Context{native: request{r: httptest.NewRequest("GET", "http://a.example:8080/x", nil)}}
	for url, want := range map[string]bool{
		"/a": false, "a": false, "?q": false, "http://a.example:8080/": false, "https://A.example:8080/b": false,
		"//b.example/": true, "/\\b.example/": true, "http://a.example/": true, "mailto:a@a.example": true, "https://a.example:8080@b.example": true,
	} {
		if got := c.external(url); got != want {
			t.Errorf("external %q: got %t", url, got)
		}
	}
}

// TestFrameOrder checks that a slow frame does not delay others.
func TestFrameOrder(t *testing.T) {
	inner := make(chan struct{})
	a := &App{}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(Frame("/slow", Fallback(Text("a"))), Frame("/fast", Fallback(Text("b")))), nil
	})
	a.Get("/slow", func(c *Context) (Node, error) { <-inner; return Text("slow"), nil })
	a.Get("/fast", func(c *Context) (Node, error) { return Group(Text("fast"), Frame("/inner", Fallback(Text("c")))), nil })
	a.Get("/inner", func(c *Context) (Node, error) { return Text("inner"), nil })
	server := httptest.NewServer(a.Handler(Options{Assets: testAssets(t)}))
	defer server.Close()
	res, err := server.Client().Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	text, open := "", true
	buffer := make([]byte, 1000)
	for {
		n, err := res.Body.Read(buffer)
		text += string(buffer[:n])
		if open && strings.Contains(text, ">inner</template>") {
			open = false
			close(inner) // otherwise the slow frame never finishes
		}
		if err != nil {
			break
		}
	}
	fast, nested, slow := strings.Index(text, ">fast<"), strings.Index(text, ">inner<"), strings.Index(text, ">slow<")
	if fast < 0 || nested < fast || slow < nested || !strings.HasSuffix(text, pageEnd) {
		t.Errorf("order: %s", text)
	}
}
