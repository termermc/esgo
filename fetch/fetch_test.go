package fetch_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pkg.termer.net/esgo/compiler"
)

// server has what the programs in testdata request.
func server(t *testing.T) *http.ServeMux {
	mux := http.NewServeMux()
	stop := make(chan struct{})
	t.Cleanup(func() { close(stop) })
	mux.HandleFunc("/user", func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "application/json")
		h.Add("X-Two", "a")
		h.Add("X-Two", "b")
		h.Set("X-Another", "c")
		io.WriteString(w, `{"name":"Ann","tags":["x","y"]}`)
	})
	mux.HandleFunc("/hi", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "hi") })
	mux.HandleFunc("/echo", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		kind := r.Header.Get("Content-Type")
		if _, boundary, ok := strings.Cut(kind, "boundary="); ok { // it is random
			body = bytes.ReplaceAll(body, []byte(boundary), []byte("BOUNDARY"))
			kind = strings.Replace(kind, boundary, "BOUNDARY", 1)
			body = []byte(strconv.Quote(string(body)))
		}
		fmt.Fprintf(w, "%s type=%s one=%s length=%t body=%s", r.Method, kind, r.Header.Get("X-One"), r.Header.Get("Content-Length") != "", body)
	})
	mux.HandleFunc("/broken-text", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "\xef\xbb\xbfa\xe2\x82b\xff") })
	mux.HandleFunc("/empty", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/user", http.StatusFound) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/count/{n}", func(w http.ResponseWriter, r *http.Request) {
		if n, _ := strconv.Atoi(r.PathValue("n")); n > 1 {
			http.Redirect(w, r, "/count/"+strconv.Itoa(n-1), http.StatusFound)
			return
		}
		http.Redirect(w, r, "/user", http.StatusFound)
	})
	mux.HandleFunc("/cut", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		io.WriteString(w, "part")
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	})
	wait := func(r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "part")
		w.(http.Flusher).Flush()
		wait(r)
	})
	mux.HandleFunc("/never", func(w http.ResponseWriter, r *http.Request) { wait(r) })
	return mux
}

func compile(t *testing.T, dir string, cfg compiler.Config) (*compiler.Result, string) {
	t.Helper()
	res, err := compiler.Compile(cfg, dir)
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	for _, f := range res.Files {
		name := filepath.Join(out, f.Path)
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(f.Code), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(out, "package.json"), []byte(`{"type":"module"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return res, out
}

// TestSame checks that a program does the same natively and in JavaScript.
func TestSame(t *testing.T) {
	s := httptest.NewServer(server(t))
	defer s.CloseClientConnections()
	hash := sha256.Sum256([]byte("hi"))
	run := func(name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), "SERVER="+s.URL, "HASH="+base64.StdEncoding.EncodeToString(hash[:]))
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
		return string(out)
	}
	want := run("go", "run", "./testdata/same")
	if !strings.HasSuffix(want, "\n31 0 true true\n") {
		t.Errorf("the program did not finish:\n%s", want)
	}
	if testing.Verbose() {
		t.Log(want)
	}
	for _, cfg := range []compiler.Config{{Development: true}, {Bundle: true}} {
		res, out := compile(t, "./testdata/same", cfg)
		if got := run("node", filepath.Join(out, res.Entries[0])); got != want {
			a, b := strings.Split(want, "\n"), strings.Split(got, "\n")
			for i := range min(len(a), len(b)) {
				if a[i] != b[i] {
					t.Errorf("bundle=%t: line %d\n--- go\n%s\n--- js\n%s", cfg.Bundle, i+1, a[i], b[i])
				}
			}
			if len(a) != len(b) {
				t.Errorf("bundle=%t: %d and %d lines", cfg.Bundle, len(a), len(b))
			}
		}
	}
}

// TestBrowser checks the options that only browsers have, in Chrome.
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
	res, out := compile(t, "./testdata/browser", compiler.Config{Bundle: true})
	mux := server(t)
	reports := make(chan string, 1)
	mux.Handle("/js/", http.StripPrefix("/js/", http.FileServer(http.Dir(out))))
	mux.HandleFunc("/report", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		reports <- string(text)
	})
	mux.HandleFunc("/who", func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		fmt.Fprintf(w, "%s %s", r.Header.Get("Cookie"), r.Referer())
	})
	mux.HandleFunc("/private", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "secret") })
	count := 0
	mux.HandleFunc("/cached", func(w http.ResponseWriter, r *http.Request) {
		count++
		w.Header().Set("Cache-Control", "max-age=1000")
		fmt.Fprint(w, count)
	})
	other := httptest.NewServer(mux)
	defer other.CloseClientConnections()
	mux.HandleFunc("/{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Header().Set("Set-Cookie", "a=1")
		fmt.Fprintf(w, `<!doctype html><script>
globalThis.other = %q
const report = (text) => fetch("/report", { method: "POST", body: text })
addEventListener("error", (e) => report("FAIL error: " + (e.error?.stack ?? e.message)))
addEventListener("unhandledrejection", (e) => report("FAIL rejection: " + (e.reason?.stack ?? e.reason)))
</script><script type="module" src="/js/%s"></script>`, other.URL, res.Entries[0])
	})
	site := httptest.NewServer(mux)
	defer site.CloseClientConnections()

	cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--user-data-dir="+t.TempDir(), site.URL+"/?page")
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
		if n := strings.Count(text, "ok "); n < 14 {
			t.Errorf("only %d checks:\n%s", n, text)
		}
	case <-time.After(30 * time.Second):
		t.Error("Chrome did not report anything")
	}
}
