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
