package dom_test

import (
	"bytes"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pkg.termer.net/esgo/compiler"
)

var update = flag.Bool("update", false, "write native.go")

// TestNative checks that the native version has the same functions, types, and comments as the one for browsers.
func TestNative(t *testing.T) {
	want, err := native("js.go")
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile("native.go", want, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile("native.go")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("native.go does not match js.go. Run: go test ./dom -run TestNative -update")
	}
}

// native returns the native version of a file, in which every function panics.
func native(name string) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, nil, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	out.WriteString(`//go:build !js

// Code generated from js.go by "go test ./dom -run TestNative -update". DO NOT EDIT.

package dom

import (
	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/esgo/weburl"
)

const browserOnly = "dom: browser only"
`)
	doc := func(g *ast.CommentGroup) {
		out.WriteString("\n")
		if g == nil {
			return
		}
		var lines []string
		for _, c := range g.List {
			if !strings.HasPrefix(c.Text, "//js:") {
				lines = append(lines, c.Text)
			}
		}
		for len(lines) > 0 && lines[len(lines)-1] == "//" {
			lines = lines[:len(lines)-1]
		}
		for _, l := range lines {
			out.WriteString(l + "\n")
		}
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			doc(d.Doc)
			d.Doc, d.Body = nil, nil
			if err := printer.Fprint(&out, fset, d); err != nil {
				return nil, err
			}
			out.WriteString(" { panic(browserOnly) }\n")
		case *ast.GenDecl:
			if d.Tok == token.IMPORT {
				continue
			}
			spec, ok := d.Specs[0].(*ast.TypeSpec)
			if !ok || len(d.Specs) != 1 || !isValue(spec.Type) {
				return nil, fmt.Errorf("%s: only functions and types that are js.Value can be in js.go", fset.Position(d.Pos()))
			}
			doc(d.Doc)
			fmt.Fprintf(&out, "type %s meta.Value\n", spec.Name)
		}
	}
	return format.Source(out.Bytes())
}

func isValue(e ast.Expr) bool {
	s, ok := e.(*ast.SelectorExpr)
	return ok && s.Sel.Name == "Value"
}

// TestBrowser runs testdata/browser in Chrome.
func TestBrowser(t *testing.T) {
	chrome := ""
	for _, name := range []string{"google-chrome-stable", "google-chrome", "chromium", "chromium-browser", "chrome"} {
		if path, err := exec.LookPath(name); err == nil {
			chrome = path
			break
		}
	}
	if chrome == "" {
		t.Skip("Chrome is not installed")
	}
	for _, cfg := range []compiler.Config{{Development: true}, {Bundle: true}} {
		t.Run(fmt.Sprintf("bundle=%t", cfg.Bundle), func(t *testing.T) {
			t.Parallel()
			run(t, chrome, cfg)
		})
	}
}

func run(t *testing.T, chrome string, cfg compiler.Config) {
	res, err := compiler.Compile(cfg, "./testdata/browser")
	if err != nil {
		t.Fatal(err)
	}
	reports := make(chan string, 10)
	mux := http.NewServeMux()
	for _, f := range res.Files {
		mux.HandleFunc("GET /js/"+f.Path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/javascript")
			io.WriteString(w, f.Code)
		})
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><body><script>
const report = (text) => fetch("/report", { method: "POST", body: text })
addEventListener("error", (e) => report("FAIL error: " + (e.error?.stack ?? e.message)))
addEventListener("unhandledrejection", (e) => report("FAIL rejection: " + (e.reason?.stack ?? e.reason)))
</script><script type="module" src="/js/%s"></script>`, res.Entries[0])
	})
	// The program loads this in a frame, since a page gets no events about its own changes of the storage.
	mux.HandleFunc("GET /storage", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<script>
localStorage.setItem("other", "x")
sessionStorage.setItem("key", "x")
localStorage.setItem("key", "new")
localStorage.removeItem("key")
localStorage.clear()
</script>`)
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: one\n\nevent: named\ndata: two\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	mux.HandleFunc("POST /report", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		reports <- string(text)
	})
	server := httptest.NewServer(mux)
	defer server.CloseClientConnections()

	cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--user-data-dir="+t.TempDir(), server.URL+"/?a=1#b")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cmd.Process.Kill()
		cmd.Wait()
		time.Sleep(200 * time.Millisecond) // its other processes still write to the directory
	}()
	select {
	case text := <-reports:
		for line := range strings.Lines(text) {
			if !strings.HasPrefix(line, "ok ") {
				t.Error(strings.TrimSpace(line))
			}
		}
		if !strings.HasSuffix(text, "ok end") {
			t.Errorf("the program did not finish:\n%s", text)
		}
	case <-time.After(30 * time.Second):
		t.Error("Chrome did not report anything")
	}
}
