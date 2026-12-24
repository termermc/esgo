// Package examples tests Kwy with its example apps, in Chrome.
package examples

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/build"
	early "pkg.termer.net/kwy/examples/early/app"
	failures "pkg.termer.net/kwy/examples/failures/app"
	forms "pkg.termer.net/kwy/examples/forms/app"
	mixed "pkg.termer.net/kwy/examples/mixed/app"
	posts "pkg.termer.net/kwy/examples/posts/app"
	"pkg.termer.net/kwy/examples/shop/app"
	styles "pkg.termer.net/kwy/examples/styles/app"
	"pkg.termer.net/kwy/examples/styles/client"
	unsafe "pkg.termer.net/kwy/examples/unsafe/app"
)

var (
	//go:embed driver_test.js
	driver string
	//go:embed tests_test.js
	scenarios string
)

// csp is strict, because pages must not need inline scripts or eval.
const csp = "default-src 'self'; style-src 'self' 'unsafe-inline'"

func buildAssets(t *testing.T, cfg build.Config) (string, *kwy.Assets) {
	t.Helper()
	cfg.Dir = ".."
	cfg.Out = t.TempDir()
	assets, err := build.Assets(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Out, assets
}

func modes(t *testing.T, f func(t *testing.T, development bool)) {
	for _, development := range []bool{false, true} {
		t.Run(fmt.Sprintf("development=%t", development), func(t *testing.T) {
			t.Parallel()
			f(t, development)
		})
	}
}

func TestServer(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/shop/..."}, Development: development})
		runChrome(t, "server", func(t *testing.T) http.Handler {
			shop, _ := app.Open()
			a := shop.App()
			var gate sync.RWMutex
			shop.Delay = func() {
				gate.RLock()
				gate.RUnlock()
			}
			mux := http.NewServeMux()
			mux.Handle("/", a.Handler(kwy.Options{Assets: assets, Development: development}))
			mux.HandleFunc("GET /@hold", func(http.ResponseWriter, *http.Request) { gate.Lock() })
			mux.HandleFunc("GET /@release", func(http.ResponseWriter, *http.Request) { gate.Unlock() })
			mux.HandleFunc("GET /@plain", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "plain") })
			return mux
		})
	})
}

func TestEarly(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/early/..."}, Development: development})
		site := early.New().Handler(kwy.Options{Assets: assets, Development: development})
		runChrome(t, "early", func(*testing.T) http.Handler { return site })
	})
}

func TestUnsafe(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/unsafe/..."}, Development: development})
		site := unsafe.New().Handler(kwy.Options{Assets: assets, Development: development})
		runChrome(t, "unsafe", func(*testing.T) http.Handler { return site })
	})
}

func TestPosts(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/posts/..."}, Development: development})
		runChrome(t, "posts", func(*testing.T) http.Handler {
			var frames atomic.Int32
			mux := http.NewServeMux()
			mux.Handle("/", posts.New().Handler(kwy.Options{Assets: assets, Development: development}))
			mux.HandleFunc("GET /@frame", func(http.ResponseWriter, *http.Request) { frames.Add(1) })
			stored := func(w http.ResponseWriter, name string, r io.Reader) {
				content, err := io.ReadAll(r)
				if err != nil {
					t.Error(err)
				}
				json.NewEncoder(w).Encode(map[string]any{"name": name, "size": len(content)})
			}
			mux.HandleFunc("POST /@upload", func(w http.ResponseWriter, r *http.Request) {
				file, _, err := r.FormFile("file")
				if err != nil {
					t.Error(err)
					return
				}
				stored(w, r.FormValue("name"), file)
			})
			mux.HandleFunc("PUT /@raw", func(w http.ResponseWriter, r *http.Request) { stored(w, r.Header.Get("X-Name"), r.Body) })
			mux.HandleFunc("GET /@missing", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-Reason", "gone")
				w.WriteHeader(404)
			})
			mux.HandleFunc("GET /@broken", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })
			mux.HandleFunc("GET /@slow", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
			mux.HandleFunc("GET /@frames", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, frames.Load()) })
			return mux
		})
	})
}

func TestFailures(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/failures/..."}, Development: development})
		runChrome(t, "failures", func(*testing.T) http.Handler {
			return unreliable(failures.New().Handler(kwy.Options{Assets: assets}))
		})
	})
}

func TestLeaving(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/failures/..."}, Development: development})
		runChrome(t, "leaving", func(*testing.T) http.Handler {
			site := failures.New().Handler(kwy.Options{Assets: assets, Development: development})
			mux := http.NewServeMux()
			mux.Handle("/", site)
			mux.HandleFunc("GET /@plain", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "plain") })
			return mux
		})
	})
}

func TestStillLoading(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		_, assets := buildAssets(t, build.Config{Packages: []string{"./examples/failures/..."}, Development: development})
		runChrome(t, "stillLoading", func(*testing.T) http.Handler {
			mux := http.NewServeMux()
			mux.Handle("/", failures.New().Handler(kwy.Options{Assets: assets, Development: development}))
			mux.HandleFunc("GET /@plain", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "plain") })
			return mux
		})
	})
}

func TestForms(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Packages: []string{"./examples/forms/..."}, Development: development})
		// The browser gets what its island uses, without what only a server checks.
		all := ""
		filepath.WalkDir(out, func(name string, d os.DirEntry, err error) error {
			if strings.HasSuffix(name, ".js") {
				data, _ := os.ReadFile(name)
				all += string(data)
			}
			return err
		})
		if !strings.Contains(all, "No x, please.") {
			t.Error("the rule of the island is missing")
		}
		for _, text := range []string{"Fill in this field", "That is no address", "Choose one of", "A code looks like"} {
			if !development && strings.Contains(all, text) {
				t.Errorf("the browser gets unused code with %q", text)
			}
		}
		runChrome(t, "forms", func(*testing.T) http.Handler {
			return unreliable(forms.New().Handler(kwy.Options{Assets: assets, Development: development}))
		})
	})
}

// slowStyles delays style sheets other than the global one until /@release. After
// /@deploy, the frame /box is from a site with a new version of that one.
func slowStyles(site http.Handler) http.Handler {
	var gate sync.RWMutex
	var deployed atomic.Bool
	global := regexp.MustCompile(`styles-\w{8}\.css`)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /@hold", func(http.ResponseWriter, *http.Request) { gate.Lock() })
	mux.HandleFunc("GET /@release", func(http.ResponseWriter, *http.Request) { gate.Unlock() })
	mux.HandleFunc("GET /@deploy", func(http.ResponseWriter, *http.Request) { deployed.Store(true) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_app/styles-new.css" {
			w.Header().Set("Content-Type", "text/css")
			io.WriteString(w, ".title { color: rgb(50, 50, 50) }")
			return
		}
		if strings.HasSuffix(r.URL.Path, ".css") && !global.MatchString(r.URL.Path) {
			gate.RLock()
			gate.RUnlock()
		}
		if !deployed.Load() || r.URL.Path != "/box" {
			site.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		site.ServeHTTP(rec, r)
		for name, values := range rec.Header() {
			w.Header()[name] = []string{global.ReplaceAllString(values[0], "styles-new.css")}
		}
		w.WriteHeader(rec.Code)
		io.WriteString(w, global.ReplaceAllString(rec.Body.String(), "styles-new.css"))
	})
	return mux
}

// noStyles checks that no code for the browser has CSS.
func noStyles(t *testing.T, out string) {
	t.Helper()
	sheets := 0
	err := filepath.WalkDir(out, func(name string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(name)
		if strings.HasSuffix(name, ".js") && strings.Contains(string(data), "rgb(") {
			t.Errorf("%s has CSS", name)
		}
		if strings.HasSuffix(name, ".css") {
			sheets++
		}
		return err
	})
	if err != nil || sheets < 5 {
		t.Errorf("there are %d style sheets, %v", sheets, err)
	}
}

func TestStyles(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Packages: []string{"./examples/styles/app", "./examples/styles/islands"}, Development: development})
		noStyles(t, out)
		runChrome(t, "styles", func(t *testing.T) http.Handler {
			var gate sync.RWMutex
			site := slowStyles(styles.New(func() { gate.RLock(); gate.RUnlock() }).Handler(kwy.Options{Assets: assets, Development: development}))
			mux := http.NewServeMux()
			mux.Handle("/", site)
			mux.HandleFunc("GET /@late", func(http.ResponseWriter, *http.Request) { gate.Lock() })
			mux.HandleFunc("GET /@ready", func(http.ResponseWriter, *http.Request) { gate.Unlock() })
			return mux
		})
	})
}

func TestStylesStatic(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Packages: []string{"./examples/styles/app", "./examples/styles/islands"}, Development: development})
		if err := build.Pages(out, styles.New(func() {}), assets, "/", "/editor", "/late", "/box", "/vendor"); err != nil {
			t.Fatal(err)
		}
		runChrome(t, "stylesStatic", func(*testing.T) http.Handler { return slowStyles(http.FileServer(http.Dir(out))) })
	})
}

func TestStylesBrowser(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Browser: "./examples/styles/browser", Development: development})
		noStyles(t, out)
		shell, err := client.New().ShellHandler(assets, kwy.P(kwy.Text("Loading…")))
		if err != nil {
			t.Fatal(err)
		}
		runChrome(t, "stylesBrowser", func(*testing.T) http.Handler { return slowStyles(shell) })
	})
}

// unreliable lets tests delay a site, or make it fail.
func unreliable(site http.Handler) http.Handler {
	var offline atomic.Bool
	var gate sync.RWMutex
	mux := http.NewServeMux()
	mux.HandleFunc("GET /@offline", func(http.ResponseWriter, *http.Request) { offline.Store(true) })
	mux.HandleFunc("GET /@online", func(http.ResponseWriter, *http.Request) { offline.Store(false) })
	mux.HandleFunc("GET /@hold", func(http.ResponseWriter, *http.Request) { gate.Lock() })
	mux.HandleFunc("GET /@release", func(http.ResponseWriter, *http.Request) { gate.Unlock() })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		gate.RLock()
		gate.RUnlock()
		if offline.Load() {
			panic(http.ErrAbortHandler) // closes the connection
		}
		site.ServeHTTP(w, r)
	})
	return mux
}

func TestStatic(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Packages: []string{"./examples/shop/..."}, Development: development})
		shop, _ := app.Open()
		a := shop.App()
		shop.Delay = func() {}
		if err := build.Pages(out, a, assets, "/", "/albums/blue", "/albums/kind", "/albums/low"); err != nil {
			t.Fatal(err)
		}
		site := http.FileServer(http.Dir(out))
		runChrome(t, "static", func(*testing.T) http.Handler { return site })
		t.Run("missing", func(t *testing.T) {
			runScenario(t, "missing", true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "history") {
					http.NotFound(w, r)
					return
				}
				site.ServeHTTP(w, r)
			}))
		})
	})
}

func TestBrowser(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Browser: "./examples/friends/browser", Development: development})
		if err := build.Shell(filepath.Join(out, "index.html"), &kwy.App{}, assets, kwy.P(kwy.Text("Loading…"))); err != nil {
			t.Fatal(err)
		}
		files := http.FileServer(http.Dir(out))
		site := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(r.URL.Path))); err != nil {
				r.URL.Path = "/"
			}
			files.ServeHTTP(w, r)
		})
		runChrome(t, "browser", func(*testing.T) http.Handler { return site })
	})
}

func TestMixed(t *testing.T) {
	modes(t, func(t *testing.T, development bool) {
		out, assets := buildAssets(t, build.Config{Packages: []string{"./examples/mixed/..."}, Browser: "./examples/mixed/browser", Development: development})
		runChrome(t, "mixed", func(t *testing.T) http.Handler {
			if err := build.Pages(out, mixed.Pages(), assets, "/", "/about"); err != nil {
				t.Fatal(err)
			}
			mux := http.NewServeMux()
			files := http.FileServer(http.Dir(out))
			mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
				// Both versions can have the same modification time, in seconds.
				w.Header().Set("Cache-Control", "no-store")
				files.ServeHTTP(w, r)
			})
			mux.HandleFunc("GET /@deploy", func(w http.ResponseWriter, _ *http.Request) {
				for _, name := range []string{"index.html", "about/index.html"} {
					name = filepath.Join(out, name)
					page, _ := os.ReadFile(name)
					os.WriteFile(name, []byte(strings.Replace(string(page), `.js"></script>`, `.js?new"></script>`, 1)), 0o644)
				}
			})
			return unreliable(mux)
		})
	})
}

// TestNoReferences checks that production builds do not mention Kwy or the Go
// packages of the app.
func TestNoReferences(t *testing.T) {
	t.Parallel()
	manifest := filepath.Join(t.TempDir(), "manifest.json")
	out, assets := buildAssets(t, build.Config{Packages: []string{"./examples/shop/..."}, Path: "/static/js", Manifest: manifest})
	shop, _ := app.Open()
	a := shop.App()
	shop.Delay = func() {}
	if err := build.Pages(out, a, assets, "/", "/albums/blue"); err != nil {
		t.Fatal(err)
	}
	if err := build.Shell(filepath.Join(out, "shell.html"), a, assets, kwy.Node{}); err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	err := filepath.WalkDir(out, func(name string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			data, err := os.ReadFile(name)
			texts[strings.TrimPrefix(name, out)] = name[len(out):] + string(data)
			return err
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	// A server that only has the output of the build.
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	assets, err = kwy.LoadAssets(os.DirFS(filepath.Join(out, "static/js")), data)
	if err != nil {
		t.Fatal(err)
	}
	h := a.Handler(kwy.Options{Assets: assets})
	for _, kind := range []string{"", "page", "frame"} {
		for _, path := range []string{"/albums/blue", "/missing", "/static/js/", "/static/js/missing.js"} {
			r := httptest.NewRequest("GET", path, nil)
			r.Header.Set("X-Partial", kind)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			texts[kind+" "+path] = fmt.Sprint(w.Header()) + w.Body.String()
		}
	}
	scripts, sheets := 0, 0
	for name, text := range texts {
		if strings.HasPrefix(name, "/static/js/") {
			scripts++
		}
		if strings.HasSuffix(name, ".css") {
			sheets++
		}
		for _, word := range []string{"kwy", "esgo", "termer", "examples/shop"} {
			if i := strings.Index(strings.ToLower(text), word); i >= 0 {
				t.Errorf("%s mentions %s: …%s…", name, word, text[max(0, i-60):min(len(text), i+60)])
			}
		}
	}
	if sheets < 2 {
		t.Errorf("only %d style sheets were checked", sheets)
	}
	if scripts-sheets < 4 {
		t.Errorf("only %d scripts were checked", scripts-sheets)
	}
}

// runChrome runs a scenario of tests_test.js on a site, with the Navigation API and
// without it.
func runChrome(t *testing.T, scenario string, site func(t *testing.T) http.Handler) {
	t.Helper()
	// Each has its own site, because the scenarios change it.
	t.Run("navigation", func(t *testing.T) { runScenario(t, scenario, false, site(t)) })
	t.Run("history", func(t *testing.T) { runScenario(t, scenario, true, site(t)) })
}

// oldBrowser removes the Navigation API from the pages of a site.
type oldBrowser struct{ http.ResponseWriter }

func (w oldBrowser) WriteHeader(status int) {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(status)
}

func (w oldBrowser) Write(b []byte) (int, error) {
	_, err := io.WriteString(w.ResponseWriter, strings.Replace(string(b), "<head>", `<head><script src="/@old.js"></script>`, 1))
	return len(b), err
}

func (w oldBrowser) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func runScenario(t *testing.T, scenario string, old bool, site http.Handler) {
	t.Helper()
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
	reports := make(chan string, 10)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/@test":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, "<!doctype html><body data-test=%q data-old=%t><script type=module>%s\n%s</script>", scenario, old, scenarios, driver)
		case "/@report":
			text, _ := io.ReadAll(r.Body)
			reports <- string(text)
		case "/@old.js":
			w.Header().Set("Content-Type", "text/javascript")
			io.WriteString(w, `Object.defineProperty(window, "navigation", { value: undefined })`)
		default:
			w.Header().Set("Content-Security-Policy", csp)
			if old {
				w = oldBrowser{w}
			}
			site.ServeHTTP(w, r)
		}
	}))
	defer server.CloseClientConnections()
	cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--disable-popup-blocking", "--disable-background-timer-throttling", "--user-data-dir="+t.TempDir(), server.URL+"/@test")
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
		count := 0
		for line := range strings.Lines(text) {
			if strings.HasPrefix(line, "ok ") {
				count++
			}
		}
		if i := strings.Index(text, "FAIL"); i >= 0 {
			t.Errorf("after %d checks: %s", count, text[i:])
		} else {
			t.Logf("%d checks passed", count)
		}
	case <-time.After(60 * time.Second):
		t.Error("Chrome did not report anything")
	}
}
