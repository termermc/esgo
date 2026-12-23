//go:build !js

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"pkg.termer.net/esgo/compiler"
	"pkg.termer.net/esgo/examples/components/cart"
	"pkg.termer.net/esgo/examples/components/counter"
	"pkg.termer.net/esgo/examples/components/messages"
	"pkg.termer.net/esgo/examples/components/search"
	"pkg.termer.net/esgo/examples/ui"
)

const style = `body { font: 16px/1.5 system-ui; max-width: 40rem; margin: 2rem auto; padding: 0 1rem }
button, input { font: inherit; margin: 0 .25rem }
[role=alert] { color: #b00020 }`

var allItems = []cart.Item{
	{ID: 1, Title: "Blue", Cents: 1250, Quantity: 2},
	{ID: 2, Title: "Kind", Cents: 905, Quantity: 1},
	{ID: 3, Title: "Low", Cents: 1100, Quantity: 1},
}

// store is the cart, which everyone shares.
type store struct {
	mu      sync.Mutex
	removed map[int]bool
}

func (s *store) props() cart.Props {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cart.Props{Items: slices.DeleteFunc(slices.Clone(allItems), func(i cart.Item) bool { return s.removed[i.ID] })}
}

func (s *store) change(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "invalid ID", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.removed[id] = r.Method == http.MethodDelete
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(s.props())
}

func (s *store) page(w http.ResponseWriter, r *http.Request) {
	props := Props{
		Cart:     s.props(),
		Counter:  counter.Props{InitialCount: 5, Label: "Likes"},
		Messages: messages.Props{URL: "/messages"},
		Search:   search.Props{InitialQuery: "new", States: []string{"New Jersey", "New York", "North Dakota", "South Dakota"}},
	}
	data, err := json.Marshal(props) // escapes <, so it is safe in a script element
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width">
<title>esgo</title>
<style>%s</style>
<div id="root">%s</div>
<script type="application/json" id="props">%s</script>
<script type="module" src="/js/main.js"></script>
</html>
`, style, ui.RenderToString(Page, props), data)
}

// client serves the program as JavaScript. Compiling again takes only a few
// milliseconds, so that changes to the source code only need a reload.
type client struct {
	compiler *compiler.Compiler
}

func (c *client) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	res, err := c.compiler.Compile("./app")
	if err != nil {
		log.Print(err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	name := path.Clean(r.PathValue("path"))
	source, isMap := strings.CutSuffix(name, ".map")
	for _, f := range res.Files {
		if f.Path != source {
			continue
		}
		if isMap {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, f.SourceMap)
			return
		}
		w.Header().Set("Content-Type", "text/javascript")
		w.Header().Set("Cache-Control", "no-cache")
		fmt.Fprint(w, f.Code)
		return
	}
	http.NotFound(w, r)
}

func sendMessages(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	for i := 1; i <= 5; i++ {
		data, _ := json.Marshal(messages.Message{Count: i, Text: "Hello at " + time.Now().Format(time.TimeOnly)})
		fmt.Fprintf(w, "data: %s\n\n", data)
		if err := http.NewResponseController(w).Flush(); err != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func main() {
	addr := flag.String("addr", "localhost:8080", "`address` to listen on")
	flag.Parse()
	s := &store{removed: map[int]bool{}}
	http.HandleFunc("GET /{$}", s.page)
	http.HandleFunc("DELETE /cart/{id}", s.change)
	http.HandleFunc("PUT /cart/{id}", s.change)
	http.HandleFunc("GET /messages", sendMessages)
	http.Handle("GET /js/{path...}", &client{compiler.New(compiler.Config{Development: true, SourceMaps: true})})
	log.Printf("http://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
