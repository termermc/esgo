//go:build !js

package kwy

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"sync"
	"testing"

	"pkg.termer.net/esgo/weburl"
)

func TestEscaping(t *testing.T) {
	var all strings.Builder
	for c := range 256 {
		all.WriteByte(byte(c))
	}
	for _, s := range []string{"", "plain/path_1.js", "&", "a<b>c", `"'`, "ä & 日本", "%2F", "a--><b", all.String()} {
		r := &renderer{b: newBuffer()}
		r.escape(s)
		if got, want := r.b.String(), html.EscapeString(s); got != want {
			t.Errorf("escape(%q) = %q, not %q", s, got, want)
		}
		r.b.Reset()
		r.mark("f", s)
		if got, want := r.b.String(), "<!--[f "+strings.ReplaceAll(weburl.EscapeComponent(s), "%2F", "/")+"-->"; got != want {
			t.Errorf("mark(%q) = %q, not %q", s, got, want)
		}
	}
}

// Pages reuse the buffers of others, so what is in one must never be in another.
func TestConcurrentPages(t *testing.T) {
	a := &App{}
	a.Get("/{id}", func(c *Context) (Node, error) {
		id := c.Param("id")
		return Group(P(Text(strings.Repeat(id, 100))), Frame("/now/"+id), Frame("/later/"+id, Fallback(Text("wait")))), nil
	})
	a.Get("/now/{id}", func(c *Context) (Node, error) { return P(Text("now " + c.Param("id"))), nil })
	a.Get("/later/{id}", func(c *Context) (Node, error) { return P(Text("later " + c.Param("id"))), nil })
	h := a.Handler(Options{Assets: testAssets(t)})
	page := func(i int) string { return body(get(t, h, fmt.Sprintf("/%04d", i), func(*http.Request) {})) }
	want := make([]string, 20)
	for i := range want {
		want[i] = page(i)
		if id := fmt.Sprintf("%04d", i); !strings.Contains(want[i], "<p>now "+id+"</p>") || !strings.Contains(want[i], "<p>later "+id+"</p>") {
			t.Fatal("content is missing: ", want[i])
		}
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for n := range 200 {
				if i := n % len(want); page(i) != want[i] {
					t.Errorf("page %d has other content", i)
				}
			}
		})
	}
	wg.Wait()
}

// Nodes are pointers, so using one again must not change it.
func TestSharedNodes(t *testing.T) {
	html := func(n Node) string {
		r := &renderer{b: newBuffer(), app: &App{}}
		r.write(n)
		return r.b.String()
	}
	option := func(v string) Node { return El("option", Attr("value", v), Text(v)) }
	options := Group(option("a"), Node{}, El("optgroup", option("b")))
	pick := func(v string) string { return html(El("select", Attr("value", v), options)) }
	const a, b = `<option value="a">`, `<option value="b">`
	for range 2 {
		if s := pick("a"); !strings.Contains(s, `<option value="a" selected="">`) || !strings.Contains(s, b) {
			t.Error("wrong option: ", s)
		}
		if s := pick("b"); !strings.Contains(s, `<option value="b" selected="">`) || !strings.Contains(s, a) {
			t.Error("wrong option: ", s)
		}
	}

	items := []Item{ID("x"), Text("one")}
	first := Div(items...)
	items[0], items[1] = ID("y"), Text("two")
	if s := html(Group(first, Div(items...), first)); s != `<div id="x">one</div><div id="y">two</div><div id="x">one</div>` {
		t.Error("a node changed: ", s)
	}

	// The zero Node is nothing, wherever it is.
	empty := El("script", Node{})
	if s := html(Group(Node{}, empty, P(Node{}, If(false, Text("no"))))); s != "<script></script><p></p>" {
		t.Error("wrong empty nodes: ", s)
	}
	if err := checkHead(Group(Node{}, empty), false); err != nil {
		t.Error(err)
	}
}
