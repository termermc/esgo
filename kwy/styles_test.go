//go:build !js

package kwy

import (
	"net/http"
	"strings"
	"testing"

	"pkg.termer.net/kwy/css"
)

var (
	testSheet  = css.New("test")
	testStyled = testSheet.Class("test-styled", "color: red")
	testLate   = css.New("test-late").Class("test-late", "color: blue")
)

func TestStyles(t *testing.T) {
	a := &App{Head: []Node{El("link", Attr("rel", "icon"), Href("/i"))}}
	a.Get("/plain", func(c *Context) (Node, error) { return P(Class("other")), nil })
	a.Get("/styled", func(c *Context) (Node, error) { return P(Class("", "other", "", testStyled)), nil })
	a.Get("/outer", func(c *Context) (Node, error) {
		return Group(Frame("/styled"), Frame("/late", Fallback(Text("…")))), nil
	})
	a.Get("/late", func(c *Context) (Node, error) { return P(Class(testLate)), nil })
	h := a.Handler(Options{Assets: testAssets(t)})
	files := map[string]string{}
	for _, f := range css.Files() {
		files[f.Sheet] = "/js/" + f.Name()
	}
	link := func(sheet string) string {
		return `<link rel="stylesheet" data-sheet href="` + files[sheet] + `">`
	}

	if page := body(get(t, h, "/plain", nil)); strings.Contains(page, "<link rel=\"stylesheet\"") {
		t.Errorf("a page without styles has a sheet: %s", page)
	}
	page := body(get(t, h, "/styled", nil))
	if !strings.Contains(page, link("test")+`<link rel="icon"`) || strings.Contains(page, link("test-late")) || !strings.Contains(page, `class="other test-styled"`) {
		t.Errorf("wrong sheets: %s", page)
	}
	if !strings.Contains(page, `data-sheets="{&#34;`+PackageID("pkg.termer.net/kwy")+`&#34;:[&#34;`+files["test"]+`&#34;,&#34;`+files["test-late"]+`&#34;]}"`) {
		t.Errorf("wrong sheets for code: %s", page)
	}
	page = body(get(t, h, "/outer", nil))
	head, _, _ := strings.Cut(page, "</head>")
	if !strings.Contains(head, link("test")) || strings.Contains(head, link("test-late")) || !strings.Contains(page, ` data-styles="`+files["test-late"]+`">`) {
		t.Errorf("wrong sheets of frames: %s", page)
	}
	res := get(t, h, "/styled", func(r *http.Request) { r.Header.Set("X-Partial", "frame") })
	if got := res.Header.Get("X-App-Styles"); got != files["test"] {
		t.Errorf("the header of a frame is %q", got)
	}
	res = get(t, h, files["test"], nil)
	if got := body(res); got != ".test-styled { color: red }\n" || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/css") || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("got %q, %v", got, res.Header)
	}
	if res := get(t, h, "/js/test-aaaaaaaa.css", nil); res.StatusCode != 404 {
		t.Errorf("a file that does not exist has the status %d", res.StatusCode)
	}
}
