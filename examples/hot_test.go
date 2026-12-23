package examples

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pkg.termer.net/esgo/compiler"
	"pkg.termer.net/esgo/hot"
)

// hotProgram is the program that TestHot changes while it runs.
var hotProgram = map[string]string{
	"text/text.go": `package text

const Mark = "!"

func Shout(s string) string { return s + Mark }
`,
	"lazy/lazy.go": `package lazy

func Text() string {
	text := "lazy one"
	return text
}
`,
	"main.go": `package main

import (
	"strconv"
	"syscall/js"

	//js:dynamic
	"example.com/hot/lazy"
	"example.com/hot/text"
	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/examples/ui"
	"pkg.termer.net/esgo/meta"
)

func open() { meta.MustDyn(func() { js.Global().Set("lazyText", lazy.Text()) }) }

type Props struct{ Label string }

type shape interface{ Name() string }

type square struct{ n int }

func (s *square) Name() string { return "square" }

var kept shape = &square{2}

func title() string { return "count" }

func label(n int) string { return "n=" + strconv.Itoa(n) }

func Count(h *ui.Handle[Props]) ui.Render {
	n := 0
	return func() ui.Node {
		return ui.Button(ui.On("click", func(ctx ui.Context, e dom.Event) {
			n++
			h.Update()
		}), ui.Text(h.Props().Label+" "+label(n)))
	}
}

func Other(h *ui.Handle[Props]) ui.Render {
	n := 0
	return func() ui.Node {
		return ui.Button(ui.On("click", func(ctx ui.Context, e dom.Event) {
			n += 10
			h.Update()
		}), ui.Text(text.Shout(kept.Name())+" "+strconv.Itoa(n)))
	}
}

func Page(h *ui.Handle[Props]) ui.Render {
	return func() ui.Node {
		return ui.Div(ui.Component(Count, Props{Label: title()}), ui.Component(Other, Props{}))
	}
}

func main() {
	js.Global().Set("runs", js.Global().Get("runs").Int()+1)
	js.Global().Set("openLazy", js.FuncOf(func(js.Value, []js.Value) any { go open(); return nil }))
	ui.Mount(dom.ByID("root"), Page, Props{})
	<-make(chan int)
}
`,
}

// hotScript runs in the page. Each step makes edits, waits for the update, and
// checks the text of the page.
const hotScript = `
import { connect, load } from "/js/@hot/client.js"
const results = []
const report = (text) => results.push(text)
const text = () => [...document.querySelectorAll("button")].map((b) => b.textContent).join(", ")
const click = async (i) => { document.querySelectorAll("button")[i].click(); await new Promise((r) => setTimeout(r)) }
let done = () => {}
connect({
  async updated({ latest, stale }) { (await load("pkg.termer.net/esgo/examples/ui.js")).Refresh(latest, stale); done("updated") },
  reload(reasons) { done("reload: " + reasons.join(", ")) },
  errors(list) { if (list.length > 0) done("errors: " + list.length) },
})
const step = async (name, wantEvent, wantText, ...edits) => {
  let got = "no update"
  done = (event) => { got = event }
  await fetch("/edit", { method: "POST", body: JSON.stringify(edits) })
  const ok = () => got === wantEvent && text() === wantText
  // With edits to several files, there can be a version with only some of them.
  for (let i = 0; i < 150 && !ok(); i++) await new Promise((r) => setTimeout(r, 10))
  report((ok() ? "ok " : "FAIL ") + name + (ok() ? "" : ": got " + got + " | " + text() + ", want " + wantEvent + " | " + wantText))
}
const until = async (f) => { while (!f()) await new Promise((r) => setTimeout(r, 10)) }
await until(() => text() !== "" && performance.getEntriesByType("resource").some((e) => e.name.includes("client.js")))
await click(0); await click(1); await click(1)
report(text() === "count n=1, square! 20" ? "ok start" : "FAIL start: " + text())
const M = "main.go", T = "text/text.go"
await step("a helper changes", "updated", "count n:1, square! 20", [M, '"n="', '"n:"'])
await step("a component changes, and keeps its state", "updated", "count n:1, square! 20", [M, "n++", "n += 2"])
await click(0)
await step("another component changes", "updated", "count n:3, square! 20", [M, "n += 10", "n += 5"])
await click(1)
await step("a function in another package", "updated", "count n:3, square?! 25", [T, "s + Mark", 's + "?" + Mark'])
await step("a new helper", "updated", "count n:3 (3), square?! 25", [M, "label(n))", 'label(n) + extra(n))'], [M, "func label", 'func extra(n int) string { return " (" + strconv.Itoa(half(n+4)) + ")" }\n\nfunc half(n int) int { return n / 2 }\n\nfunc label'])
await click(0)
await step("the new helper changes", "updated", "count n:5 [4], square?! 25", [M, '" ("', '" ["'], [M, '")" }', '"]" }'])
await step("a helper of the new helper changes", "updated", "count n:5 [3], square?! 25", [M, "return n / 2", "return n / 3"])
await step("a new export and constant", "updated", "count N:5 [3], square?! 25", [T, "func Shout", 'const Big = "N"\n\nfunc Upper(s string) string { return Big + s[1:] }\n\nfunc Shout'], [M, 'return "n:" +', 'return text.Upper("n:") +'])
await step("the new export changes", "updated", "count N5 [3], square?! 25", [T, "s[1:]", "s[2:]"])
await step("a method changes", "updated", "count N5 [3], Square?! 25", [M, 'return "square"', 'return "Square"'])
await step("a new method on a class", "updated", "count N5 [3], Square4?! 25", [M, "func (s *square) Name() string {", "func (s *square) area() int { return s.n * s.n }\n\nfunc (s *square) Name() string {"], [M, 'return "Square"', 'return "Square" + strconv.Itoa(s.area())'], [M, "type square", "type sized interface{ area() int }\n\ntype square"])
await step("new props", "updated", "total N5 [3], Square4?! 25", [M, '"count"', '"total"'])
await step("a mistake", "errors: 1", "total N5 [3], Square4?! 25", [M, "return n / 3", "return n / m"])
await step("the mistake is fixed", "updated", "total N5 [9], Square4?! 25", [M, "return n / m", "return n"])
await click(0); await click(1)
report(text() === "total N7 [11], Square4?! 30" ? "ok still works" : "FAIL still works: " + text())
const lazy = async (name, want) => {
  openLazy()
  for (let i = 0; i < 100 && globalThis.lazyText !== want; i++) await new Promise((r) => setTimeout(r, 10))
  report((globalThis.lazyText === want ? "ok " : "FAIL ") + name + ": " + globalThis.lazyText)
}
const L = "lazy/lazy.go", now = "total N7 [11], Square4?! 30"
await step("a package that is not loaded yet changes", "updated", now, [L, "lazy one", "lazy two"])
await step("it changes again", "updated", now, [L, "return text", "return more(text)"], [L, "func Text", 'func more(s string) string { for range 2 { s += "." }; return s }\n\nfunc Text'])
await lazy("it catches up when it is loaded", "lazy two..")
await step("it changes after it was loaded", "updated", now, [L, "lazy two", "lazy three"])
await lazy("it is up to date", "lazy three..")
await step("setup changes, so it starts again", "updated", "total N100 [104], Square4?! 30", [M, "n := 0", "n := 100"])
await click(0)
await step("the new version keeps its state too", "updated", "total=N102 [106], Square4?! 30", [M, 'Label+" "', 'Label+"="'])
await step("the root component changes", "updated", "total=N102 [106]", [M, ", ui.Component(Other, Props{})", ""])
report(globalThis.runs === 1 ? "ok main ran once" : "FAIL main ran " + globalThis.runs + " times")
await step("a type changes", "reload: func main changed, type Props changed", "total=N102 [106]", [M, "Label string }", "Label string; More int }"])
await fetch("/report", { method: "POST", body: results.join("\n") })
`

// TestHot changes a program while it runs in a browser.
func TestHot(t *testing.T) {
	t.Parallel()
	chrome := findChrome(t)
	repo, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mod := "module example.com/hot\n\ngo 1.27\n"
	for _, name := range []string{"examples", "meta", "compiler", "hot"} {
		mod += "\nrequire pkg.termer.net/esgo/" + name + " v0.0.0\n\nreplace pkg.termer.net/esgo/" + name + " => " + filepath.Join(repo, name) + "\n"
	}
	write("go.mod", mod)
	for name, text := range hotProgram {
		write(name, strings.ReplaceAll(strings.ReplaceAll(text, "ui.Context", "context.Context"), "import (\n\t\"strconv\"", "import (\n\t\"context\"\n\t\"strconv\""))
	}

	server := hot.NewServer(compiler.Config{Dir: dir, Env: []string{"GOWORK=off", "GOFLAGS=-mod=mod"}, SourceMaps: true}, ".")
	server.Interval = 20 * time.Millisecond
	reports := make(chan string, 100)
	mux := http.NewServeMux()
	mux.Handle("GET /js/", http.StripPrefix("/js", server))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, `<!doctype html><meta charset="utf-8"><body><div id="root"></div>
<script>
globalThis.runs = 0
const send = (text) => fetch("/report", { method: "POST", body: text })
addEventListener("error", (e) => send("FAIL error: " + (e.error?.stack ?? e.message)))
addEventListener("unhandledrejection", (e) => send("FAIL rejection: " + (e.reason?.stack ?? e.reason)))
const log = console.error
console.error = (...args) => { send("FAIL " + args.map((a) => a?.stack ?? a).join(" ")); log(...args) }
</script>
<script type="module" src="/js/main.js"></script>
<script type="module" async>`+hotScript+`</script>`)
	})
	mux.HandleFunc("POST /edit", func(w http.ResponseWriter, r *http.Request) {
		var edits [][3]string
		if err := json.NewDecoder(r.Body).Decode(&edits); err != nil {
			reports <- "FAIL " + err.Error()
		}
		texts := map[string]string{}
		for _, e := range edits {
			if texts[e[0]] == "" {
				data, _ := os.ReadFile(filepath.Join(dir, e[0]))
				texts[e[0]] = string(data)
			}
			if !strings.Contains(texts[e[0]], e[1]) {
				reports <- "FAIL no " + e[1] + " in " + e[0]
			}
			texts[e[0]] = strings.Replace(texts[e[0]], e[1], e[2], 1)
		}
		for name, text := range texts {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
				reports <- "FAIL " + err.Error()
			}
		}
	})
	mux.HandleFunc("POST /report", func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		reports <- string(text)
	})
	runChrome(t, chrome, mux, reports)
}
