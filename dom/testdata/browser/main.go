//go:build js

// Command browser checks package dom in a browser.
package main

import (
	"strconv"
	"strings"
	"syscall/js"
	"time"

	"pkg.termer.net/esgo/dom"
	"pkg.termer.net/esgo/meta"
)

var lines []string

func equal(name, got, want string) {
	if got == want {
		lines = append(lines, "ok "+name)
	} else {
		lines = append(lines, "FAIL "+name+": got "+got+", want "+want)
	}
}

func check(name string, ok bool) { equal(name, strconv.FormatBool(ok), "true") }

// send sends a real event of a class, with some of its properties.
func send(el dom.Element, class, name string, init map[string]any) {
	js.Value(el).Call("dispatchEvent", js.Global().Get(class).New(name, meta.Object(init)))
}

func byID(id string) dom.Element {
	el, ok := dom.ByID(id)
	if !ok {
		panic("no " + id)
	}
	return el
}

// waitFor waits until f is true.
func waitFor(name string, f func() bool) {
	for range 200 {
		if f() {
			check(name, true)
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	check(name, false)
}

type picked struct {
	Name  string
	Count int
}

func main() {
	root := dom.Create("div")
	js.Global().Get("document").Get("body").Call("append", js.Value(root))
	js.Value(root).Set("innerHTML", `<div id="outer" data-id="7" style="position:absolute;left:10px;top:20px;width:100px;height:50px"><span id="inner">a<b>b</b></span></div>
<form id="form"><input id="input" name="i" value="v" required><input id="check" type="checkbox" checked><input id="files" type="file"></form>
<dialog id="dialog"></dialog><div id="editor" contenteditable style="position:absolute;top:100px">hello</div><p id="far" style="position:absolute;top:5000px">far</p>`)

	testElements()
	testEvents()
	testForms()
	testTransfer()
	testEditor()
	testPage()

	lines = append(lines, "ok end")
	js.Global().Call("report", strings.Join(lines, "\n"))
}

func testElements() {
	outer, inner := byID("outer"), byID("inner")
	_, ok := dom.ByID("none")
	check("no element", !ok)
	check("matches", inner.Matches("#outer > span") && !inner.Matches("div"))
	el, ok := inner.Closest("[data-id]")
	check("closest", ok && el.Equal(outer))
	_, ok = inner.Closest("form")
	check("not closest", !ok)
	el, ok = outer.Find("b")
	check("find", ok && el.Text() == "b")
	_, ok = outer.Find("i")
	check("not found", !ok)

	id, ok := outer.Attr("data-id")
	check("attribute", ok && id == "7")
	outer.SetAttr("data-id", "")
	id, ok = outer.Attr("data-id")
	check("empty attribute", ok && id == "")
	outer.RemoveAttr("data-id")
	_, ok = outer.Attr("data-id")
	check("no attribute", !ok)

	equal("text", inner.Text(), "ab")
	equal("HTML", inner.HTML(), "a<b>b</b>")
	inner.SetText("<i>")
	equal("set text", inner.HTML(), "&lt;i&gt;")
	const dirty = `<p class="x" title="t" onclick="alert(1)">a<a href="/">b</a><u>c</u></p><script>alert(1)</script>`
	inner.SetHTML(dirty, dom.Sanitizer{Elements: []string{"p"}, Unwrap: []string{"a"}, Attributes: []string{"title"}})
	equal("set HTML", inner.HTML(), `<p title="t">ab</p>`)
	inner.SetHTML(dirty, dom.Sanitizer{Elements: []string{"p", "script"}, Attributes: []string{"onclick"}})
	equal("set unsafe HTML", inner.HTML(), `<p>a</p>`)
	inner.SetHTML("a<b>b</b>", dom.Sanitizer{})
	equal("set HTML without elements", inner.HTML(), "a")

	check("bounds", outer.Bounds() == dom.Rect{Left: 10, Top: 20, Width: 100, Height: 50})
	far := byID("far")
	far.ScrollIntoView(dom.ScrollOptions{Block: dom.AlignNearest, Behavior: dom.ScrollInstant})
	b := far.Bounds()
	check("scroll", b.Top > 0 && b.Top < js.Global().Get("innerHeight").Float() && outer.Bounds().Top < 0)
	outer.ScrollIntoView(dom.ScrollOptions{})
	check("scroll back", outer.Bounds().Top >= 0)

	dialog := byID("dialog")
	dialog.ShowModal()
	check("modal", dialog.Matches(":modal"))
	dialog.Close("yes")
	equal("closed", dialog.ReturnValue(), "yes")
}

func testEvents() {
	outer, inner := byID("outer"), byID("inner")
	var got []string
	stop := outer.On("click", func(e dom.Event) {
		check("target", e.Target().Equal(outer) && e.Source().Equal(inner) && !e.Source().Equal(outer))
		e.StopPropagation()
		got = append(got, "outer")
	})
	stopDocument := dom.OnDocument("click", func(dom.Event) { got = append(got, "document") })
	send(inner, "MouseEvent", "click", map[string]any{"bubbles": true})
	stop()
	send(inner, "MouseEvent", "click", map[string]any{"bubbles": true})
	stopDocument()
	send(inner, "MouseEvent", "click", map[string]any{"bubbles": true})
	equal("listeners", strings.Join(got, " "), "outer document")

	stop = dom.OnWindow("keydown", func(e dom.Event) {
		check("key", e.Key() == "k" && e.Ctrl() && !e.Shift() && !e.Alt() && e.Meta() && e.Composing())
	})
	send(inner, "KeyboardEvent", "keydown", map[string]any{"bubbles": true, "key": "k", "ctrlKey": true, "metaKey": true, "isComposing": true})
	stop()
	stop = dom.OnWindow("pointermove", func(e dom.Event) {
		x, y := e.Position()
		check("pointer", x == 3 && y == 4 && e.PointerID() == 5 && e.Shift() && e.Alt())
	})
	send(inner, "PointerEvent", "pointermove", map[string]any{"bubbles": true, "clientX": 3, "clientY": 4, "pointerId": 5, "shiftKey": true, "altKey": true})
	stop()

	// A handler can wait, but only prevent the default before.
	done := make(chan string, 1)
	stop = outer.On("pick", func(e dom.Event) {
		p := dom.Detail[picked](e)
		if p.Count > 1 {
			e.PreventDefault()
		}
		time.Sleep(time.Millisecond)
		done <- p.Name
	})
	check("dispatch", dom.Dispatch(inner, "pick", picked{"a", 1}))
	equal("detail", <-done, "a")
	check("dispatch prevented", !dom.Dispatch(inner, "pick", picked{"b", 2}))
	<-done
	stop()
}

func testForms() {
	input, form := byID("input"), byID("form")
	equal("type", input.Type(), "text")
	check("checked", byID("check").Checked())
	el, ok := input.Form()
	check("form", ok && el.Equal(form))
	_, ok = byID("editor").Closest("form")
	check("no form", !ok)

	typed, sent := "", 0
	stop := form.On("input", func(e dom.Event) { typed = e.Source().Value() })
	stopSubmit := form.On("submit", func(e dom.Event) {
		e.PreventDefault()
		sent++
	})
	input.SetValue("")
	input.Trigger("input")
	check("trigger", typed == "")
	check("validation message", input.ValidationMessage() != "")
	form.RequestSubmit()
	check("invalid forms are not sent", sent == 0)
	input.SetValue("new")
	input.Trigger("input")
	equal("trigger with a value", typed, "new")
	form.RequestSubmit()
	check("submit", sent == 1)
	input.SetCustomValidity("wrong")
	equal("custom validity", input.ValidationMessage(), "wrong")
	stop()
	stopSubmit()

	check("no files", len(byID("files").Files()) == 0)
}

func testTransfer() {
	outer := byID("outer")
	data := js.Global().Get("DataTransfer").New()
	stopStart := outer.On("dragstart", func(e dom.Event) { e.Dragged().Set("app/id", "7") })
	send(outer, "DragEvent", "dragstart", map[string]any{"dataTransfer": data})
	stopStart()
	stop := outer.On("drop", func(e dom.Event) {
		d := e.Dragged()
		check("dropped data", d.Has("app/id") && d.Get("app/id") == "7" && !d.Has(dom.TransferFiles) && !d.Has("other") && d.Get("other") == "" && len(d.Files()) == 0)
	})
	send(outer, "DragEvent", "drop", map[string]any{"dataTransfer": data})
	stop()

	data = js.Global().Get("DataTransfer").New()
	data.Get("items").Call("add", js.Global().Get("File").New([]any{"text"}, "a.txt", meta.Object(map[string]string{"type": "text/plain"})))
	stop = outer.On("drop", func(e dom.Event) {
		files := e.Dragged().Files()
		check("dropped files", e.Dragged().Has(dom.TransferFiles) && len(files) == 1 && files[0].Name() == "a.txt" && files[0].Size() == 4 && files[0].Type() == "text/plain")
	})
	send(outer, "DragEvent", "drop", map[string]any{"dataTransfer": data})
	stop()

	data = js.Global().Get("DataTransfer").New()
	data.Call("setData", "text/html", "<b>x</b>")
	stop = outer.On("paste", func(e dom.Event) {
		equal("pasted", e.Clipboard().Get("text/html"), "<b>x</b>")
		equal("pasted nothing", e.Clipboard().Get("text/plain"), "")
	})
	send(outer, "ClipboardEvent", "paste", map[string]any{"clipboardData": data})
	stop()
}

func testEditor() {
	editor := byID("editor")
	editor.Focus()
	end := editor.Content()
	check("range is in", end.In(editor) && !end.In(byID("outer")))
	end.CollapseToEnd()
	end.Select()
	kept, ok := dom.Selection()
	check("selection", ok && kept.In(editor))
	byID("input").Focus()
	byID("input").Select()
	editor.Focus()
	kept.Select()
	check("command", dom.ExecCommand("insertHTML", " <b>you</b>"))
	equal("inserted", strings.ReplaceAll(editor.HTML(), "&nbsp;", " "), "hello <b>you</b>")
	js.Global().Call("getSelection").Call("removeAllRanges")
	_, ok = dom.Selection()
	check("no selection", !ok)
}

func testPage() {
	s := dom.LocalStorage()
	_, ok := s.Get("key")
	check("nothing stored", !ok)
	check("store", s.Set("key", "") == nil)
	v, ok := s.Get("key")
	check("stored", ok && v == "")
	check("too much to store", s.Set("big", strings.Repeat("x", 20<<20)) != nil)
	check("session storage", dom.SessionStorage().Set("only", "x") == nil)
	_, ok = s.Get("only")
	check("storages are not the same", !ok)
	s.Remove("key")
	_, ok = s.Get("key")
	check("remove", !ok)

	var changes []string
	stop := s.OnChange("key", func(value string, ok bool) { changes = append(changes, value+" "+strconv.FormatBool(ok)) })
	frame := dom.Create("iframe")
	frame.SetAttr("src", "/storage")
	js.Global().Get("document").Get("body").Call("append", js.Value(frame))
	waitFor("storage changes", func() bool { return strings.Join(changes, ",") == "new true, false, false" })
	stop()

	var events []string
	source := dom.NewEventSource("/events")
	source.On("message", func(e dom.Event) { events = append(events, e.Data()) })
	source.On("named", func(e dom.Event) { events = append(events, "named "+e.Data()) })
	waitFor("events from the server", func() bool { return strings.Join(events, ",") == "one,named two" })
	source.Close()

	u := dom.Location()
	check("location", u.Search() == "?a=1" && u.Hash() == "#b" && u.Origin() == js.Global().Get("origin").String())
	u.SetHash("c")
	equal("location is a copy", dom.Location().Hash(), "#b")
	check("visible", !dom.Hidden())

	// Without the clipboard, as on a page without HTTPS, this is an error and not a panic.
	js.Global().Get("Object").Call("defineProperty", js.Global().Get("navigator"), "clipboard", meta.Object(map[string]any{"value": js.Undefined(), "configurable": true}))
	check("no clipboard", dom.WriteClipboard("x") != nil)
	copied := ""
	js.Global().Get("Object").Call("defineProperty", js.Global().Get("navigator"), "clipboard", meta.Object(map[string]any{"value": meta.Object(map[string]any{
		"writeText": js.FuncOf(func(_ js.Value, args []js.Value) any {
			copied = args[0].String()
			return js.Global().Get("Promise").Call("resolve")
		}),
	})}))
	check("clipboard", dom.WriteClipboard("text") == nil && copied == "text")

	js.Global().Set("confirm", js.FuncOf(func(_ js.Value, args []js.Value) any { return args[0].String() == "yes?" }))
	check("confirm", dom.Confirm("yes?") && !dom.Confirm("no?"))

	shown := ""
	class := js.FuncOf(func(_ js.Value, args []js.Value) any {
		shown = args[0].String() + " " + args[1].Get("body").String()
		return nil
	})
	js.Global().Set("Notification", js.Global().Get("Function").New("f", "return function (...args) { f(...args) }").Invoke(class))
	js.Global().Get("Notification").Set("requestPermission", js.FuncOf(func(js.Value, []js.Value) any { return js.Global().Get("Promise").Call("resolve", "granted") }))
	check("ask to notify", dom.AskToNotify())
	check("notify", dom.Notify("title", "text") == nil && shown == "title text")
	js.Global().Set("Notification", js.Undefined())
	check("no notifications", !dom.AskToNotify() && dom.Notify("title", "") != nil)
}
