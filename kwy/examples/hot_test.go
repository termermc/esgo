package examples

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/build"
	"pkg.termer.net/kwy/examples/shop/app"
)

// copyModule copies the source code of this module, so that a test can change it.
func copyModule(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir("..", func(name string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "dist" || d.Name() == ".kwy" {
				return filepath.SkipDir
			}
			return nil
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("..", name)
		if err != nil {
			return err
		}
		if rel == "go.mod" {
			data = []byte(strings.ReplaceAll(string(data), "=> ../", "=> "+repo+"/"))
		}
		out := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// evalCSP is what updates need.
const evalCSP = csp + "; script-src 'self' 'unsafe-eval'"

// editable adds a URL that changes files in dir to a site.
func editable(dir, policy string, site http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Del("Content-Security-Policy") // from runScenario
		if policy != "" {
			w.Header().Set("Content-Security-Policy", policy)
		}
		site.ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /@edit", func(w http.ResponseWriter, r *http.Request) {
		var edits [][3]string
		err := json.NewDecoder(r.Body).Decode(&edits)
		texts := map[string]string{}
		for _, e := range edits {
			if _, ok := texts[e[0]]; !ok && err == nil {
				var data []byte
				data, err = os.ReadFile(filepath.Join(dir, e[0]))
				texts[e[0]] = string(data)
			}
			if err == nil && !strings.Contains(texts[e[0]], e[1]) {
				err = fmt.Errorf("no %s in %s", e[1], e[0])
			}
			texts[e[0]] = strings.Replace(texts[e[0]], e[1], e[2], 1)
		}
		for name, text := range texts {
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644)
			}
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
	})
	return mux
}

func develop(t *testing.T, cfg build.Config) *kwy.Assets {
	t.Helper()
	assets, err := build.Develop(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return assets
}

func TestHotIslands(t *testing.T) {
	t.Parallel()
	runChrome(t, "hotIslands", func(t *testing.T) http.Handler {
		dir := copyModule(t)
		shop, _ := app.Open()
		a := shop.App()
		shop.Delay = func() {}
		return editable(dir, evalCSP, a.Handler(kwy.Options{Assets: develop(t, build.Config{Dir: dir, Packages: []string{"./examples/shop/..."}}), Development: true}))
	})
}

func TestHotRoutes(t *testing.T) { testHotRoutes(t, "hotRoutes", "state") }

func TestHotBroken(t *testing.T) { testHotRoutes(t, "hotBroken", "mistake") }

func TestHotStrict(t *testing.T) { testHotRoutes(t, "hotStrict", "state") }

// TestDev changes the server of an app. The policy of its pages does not allow eval, but
// the command changes that.
func TestDev(t *testing.T) { testDev(t, "dev", false) }

// TestDevYaegi does the same with the interpreter.
func TestDevYaegi(t *testing.T) { testDev(t, "devYaegi", true) }

func TestHotStyles(t *testing.T) {
	t.Parallel()
	runChrome(t, "hotStyles", func(t *testing.T) http.Handler {
		dir := copyModule(t)
		shop, _ := app.Open()
		a := shop.App()
		shop.Delay = func() {}
		return editable(dir, evalCSP, a.Handler(kwy.Options{Assets: develop(t, build.Config{Dir: dir, Packages: []string{"./examples/shop/..."}}), Development: true}))
	})
}

func TestDevStyles(t *testing.T) { testDev(t, "devStyles", false) }

func TestDevStylesYaegi(t *testing.T) { testDev(t, "devStyles", true) }

func testDev(t *testing.T, scenario string, interpret bool) {
	t.Parallel()
	runChrome(t, scenario, func(t *testing.T) http.Handler {
		dir := copyModule(t)
		name := filepath.Join(dir, "examples/shop/app/app.go")
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(data), "\treturn mux\n", "\treturn http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {\n\t\tw.Header().Set(\"Content-Security-Policy\", "+strconv.Quote(csp)+")\n\t\tmux.ServeHTTP(w, r)\n\t})\n", 1)
		text = strings.Replace(text, "time.Sleep(time.Second)", "", 1)
		if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		site, err := build.NewDevServer(build.Config{Dir: dir}, "./examples/shop/app")
		if err != nil {
			t.Fatal(err)
		}
		site.Log = log.New(t.Output(), "", 0)
		if interpret {
			if err := site.Interpret(); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			site.Run(ctx)
			close(done)
		}()
		t.Cleanup(func() { cancel(); <-done })
		// Pages wait for the first build, but the scenario does not wait for long.
		site.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
		return editable(dir, "", site)
	})
}

// testHotRoutes runs a scenario on friends, which gets its state from an expression.
func testHotRoutes(t *testing.T, scenario, state string) {
	t.Parallel()
	runChrome(t, scenario, func(t *testing.T) http.Handler {
		dir := copyModule(t)
		name := filepath.Join(dir, "examples/friends/browser/main.go")
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(strings.Replace(string(data), "app.New(state)", "app.New("+state+")", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		assets := develop(t, build.Config{Dir: dir, Browser: "./examples/friends/browser"})
		shell, err := (&kwy.App{}).ShellHandler(assets, kwy.P(kwy.Text("Loading…")))
		if err != nil {
			t.Fatal(err)
		}
		if scenario == "hotStrict" {
			return editable(dir, csp, shell)
		}
		return editable(dir, evalCSP, shell)
	})
}

// TestDevFallback runs an app that the interpreter cannot load.
func TestDevFallback(t *testing.T) {
	t.Parallel()
	dir := copyModule(t)
	name := filepath.Join(dir, "examples/early/app/init.go")
	write := func(code string) {
		t.Helper()
		if err := os.WriteFile(name, []byte("package app\n\n"+code), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("import . \"pkg.termer.net/kwy\"\n\nfunc Open() (site, error) { return site{}, nil }\n\ntype site struct{}\n\nfunc (site) App() *App { return New() }\n\nfunc init() { panic(\"too early\") }\n")
	var logged strings.Builder
	site, err := build.NewDevServer(build.Config{Dir: dir}, "./examples/early/app")
	if err != nil {
		t.Fatal(err)
	}
	site.Log = log.New(&logged, "", 0)
	if err := site.Interpret(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		site.Run(ctx)
		close(done)
	}()
	get := func() string {
		w := httptest.NewRecorder()
		site.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		return w.Body.String()
	}
	if page := get(); !strings.Contains(page, "too early") {
		t.Errorf("the page does not have the error:\n%s", page)
	}
	write("import . \"pkg.termer.net/kwy\"\n\nfunc Open() (site, error) { return site{}, nil }\n\ntype site struct{}\n\nfunc (site) App() *App { return New() }\n")
	for deadline := time.Now().Add(20 * time.Second); !strings.Contains(get(), "data-app"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Error("the compiled server does not work")
			break
		}
	}
	cancel()
	<-done
	if !strings.Contains(logged.String(), "the interpreter cannot run it") {
		t.Errorf("logged:\n%s", &logged)
	}
}
