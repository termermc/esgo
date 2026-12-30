package example

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"pkg.termer.net/esgo/compiler"
	"pkg.termer.net/esgo/example/components/cart"
	"pkg.termer.net/esgo/example/components/counter"
	"pkg.termer.net/esgo/example/components/messages"
	"pkg.termer.net/esgo/example/components/search"
	"pkg.termer.net/esgo/example/ui"
)

// TestBrowser compiles the browser command, and runs it in Chrome on a page that
// native Go rendered.
func TestBrowser(t *testing.T) {
	chrome := findChrome(t)
	kind := cart.Item{ID: 2, Title: "Kind", Cents: 905, Quantity: 1}
	cartProps := cart.Props{Items: []cart.Item{{ID: 1, Title: "Blue", Cents: 1250, Quantity: 2}, kind}}
	counterProps := counter.Props{InitialCount: 5, Label: "<Likes> & \"more\""}
	messagesProps := messages.Props{URL: "/messages"}
	searchProps := search.Props{InitialQuery: "new", States: []string{"New York", "North Dakota", "South Dakota", "Newfoundland"}}
	props, err := json.Marshal(map[string]any{"Cart": cartProps, "Counter": counterProps, "Messages": messagesProps, "Search": searchProps}, jsontext.EscapeForHTML(true))
	if err != nil {
		t.Fatal(err)
	}
	page := `<!doctype html><meta charset="utf-8"><body>` +
		`<div id="Cart">` + ui.RenderToString(cart.Cart, cartProps) + `</div>` +
		`<div id="Counter">` + ui.RenderToString(counter.Counter, counterProps) + `</div>` +
		`<div id="Messages">` + ui.RenderToString(messages.Messages, messagesProps) + `</div>` +
		`<div id="Search">` + ui.RenderToString(search.Search, searchProps) + `</div>` +
		`<script type="application/json" id="props">` + string(props) + `</script>
<script>
const report = (text) => fetch("/report", { method: "POST", body: text })
addEventListener("error", (e) => report("FAIL error: " + (e.error?.stack ?? e.message)))
addEventListener("unhandledrejection", (e) => report("FAIL rejection: " + (e.reason?.stack ?? e.reason)))
const wait = setTimeout
setTimeout = (f, ms) => wait(f, ms / 20)
</script>
<script type="module" src="/js/%s"></script>`

	for _, cfg := range []compiler.Config{{}, {Development: true, SourceMaps: true}, {Bundle: true}} {
		t.Run(fmt.Sprintf("development=%t,bundle=%t", cfg.Development, cfg.Bundle), func(t *testing.T) {
			t.Parallel()
			res, err := compiler.Compile(cfg, "./browser")
			if err != nil {
				t.Fatal(err)
			}
			reports := make(chan string, 100)
			mux := http.NewServeMux()
			mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				io.WriteString(w, strings.Replace(page, "/js/%s", "/js/"+res.Entries[0], 1))
			})
			for _, f := range res.Files {
				mux.HandleFunc("GET /js/"+f.Path, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/javascript")
					io.WriteString(w, f.Code)
				})
			}
			mux.HandleFunc("GET /messages", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"count\":1,\"message\":\"hi\"}\n\ndata: {\n\ndata: {\"count\":2,\"message\":\"<b>\"}\n\n")
				w.(http.Flusher).Flush()
				<-r.Context().Done()
			})
			removed := false
			// The undo test does not wait for the first deletion, but the server must
			// not see its requests in the wrong order.
			deleted := make(chan bool, 10)
			respond := func(w http.ResponseWriter) {
				current := cartProps
				if removed {
					current = cart.Props{Items: []cart.Item{kind}}
				}
				json.MarshalWrite(w, current)
			}
			mux.HandleFunc("DELETE /cart/1", func(w http.ResponseWriter, r *http.Request) {
				removed = true
				respond(w)
				w.(http.Flusher).Flush()
				deleted <- true
			})
			mux.HandleFunc("PUT /cart/1", func(w http.ResponseWriter, r *http.Request) {
				<-deleted
				removed = false
				respond(w)
			})
			mux.HandleFunc("DELETE /cart/2", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) })
			mux.HandleFunc("POST /report", func(w http.ResponseWriter, r *http.Request) {
				text, _ := io.ReadAll(r.Body)
				reports <- string(text)
			})
			runChrome(t, chrome, mux, reports)
		})
	}
}

// findChrome returns the path of Chrome, or skips the test.
func findChrome(t *testing.T) string {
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
	return chrome
}

// runChrome opens a page and waits for its report. Every line must start with ok.
func runChrome(t *testing.T, chrome string, h http.Handler, reports chan string) {
	t.Helper()
	server := httptest.NewServer(h)
	defer server.CloseClientConnections()

	cmd := exec.Command(chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--user-data-dir="+t.TempDir(), server.URL)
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
				t.Errorf("%s", text)
				return
			}
		}
		t.Logf("%s", text)
	case <-time.After(30 * time.Second):
		t.Fatal("the page did not report its results")
	}
}
