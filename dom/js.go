//go:build js

package dom

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/esgo/weburl"
)

// Event is an event of an element, the document, or the window.
type Event js.Value

//js:inline
//js:readonly
func (e Event) PreventDefault() { js.Value(e).Call("preventDefault") }

//js:inline
//js:readonly
func (e Event) StopPropagation() { js.Value(e).Call("stopPropagation") }

// Target returns the element that the handler is on, which JavaScript calls currentTarget. Call it before the handler
// waits for something, because browsers forget it then.
//
//js:readonly
func (e Event) Target() Element {
	el := js.Value(e).Get("currentTarget")
	if el.IsNull() {
		panic("dom: Event.Target must be called before the handler waits for something")
	}
	return Element(el)
}

// Source returns the element that the event is from, which JavaScript calls target. It is the one that the handler is
// on, or one inside of it.
//
//js:inline
//js:readonly
func (e Event) Source() Element { return Element(js.Value(e).Get("target")) }

// Key returns the key of a keyboard event, such as Enter.
//
//js:inline
//js:readonly
func (e Event) Key() string { return js.Value(e).Get("key").String() }

// Shift reports whether the Shift key was held during a keyboard or pointer event.
//
//js:inline
//js:readonly
func (e Event) Shift() bool { return js.Value(e).Get("shiftKey").Bool() }

// Ctrl reports whether the Ctrl key was held during a keyboard or pointer event.
//
//js:inline
//js:readonly
func (e Event) Ctrl() bool { return js.Value(e).Get("ctrlKey").Bool() }

// Alt reports whether the Alt key was held during a keyboard or pointer event, which is Option on a Mac.
//
//js:inline
//js:readonly
func (e Event) Alt() bool { return js.Value(e).Get("altKey").Bool() }

// Meta reports whether the Cmd or Windows key was held during a keyboard or pointer event.
//
//js:inline
//js:readonly
func (e Event) Meta() bool { return js.Value(e).Get("metaKey").Bool() }

// Composing reports whether a keyboard event is part of writing with an input method. Enter then chooses a word.
//
//js:inline
//js:readonly
func (e Event) Composing() bool { return js.Value(e).Get("isComposing").Bool() }

// Position returns where in the window a pointer event is, like Element.Bounds.
//
//js:readonly
func (e Event) Position() (x, y float64) {
	return js.Value(e).Get("clientX").Float(), js.Value(e).Get("clientY").Float()
}

// PointerID returns which pointer an event is from, since a screen can be touched with several fingers.
//
//js:inline
//js:readonly
func (e Event) PointerID() int { return js.Value(e).Get("pointerId").Int() }

// Data returns the text of a message event, such as those of an EventSource.
//
//js:inline
//js:readonly
func (e Event) Data() string { return js.Value(e).Get("data").String() }

// Dragged returns what a drag event drags.
//
//js:inline
//js:readonly
func (e Event) Dragged() Transfer { return Transfer(js.Value(e).Get("dataTransfer")) }

// Clipboard returns what a paste event pastes, or what a copy or cut event should copy.
//
//js:inline
//js:readonly
func (e Event) Clipboard() Transfer { return Transfer(js.Value(e).Get("clipboardData")) }

// Transfer is what is dragged or pasted. It can have the same thing in several kinds, which are media types such as
// text/plain, or names that an app makes up. Browsers write kinds in lower case.
type Transfer js.Value

// Has reports whether there is data of a kind, or files with TransferFiles.
//
//js:inline
//js:readonly
func (t Transfer) Has(kind string) bool {
	return js.Value(t).Get("types").Call("includes", kind).Bool()
}

// Get returns the data of a kind, or an empty string if there is none. While something is dragged, only the drop event
// can see the data, and others only its kinds.
//
//js:inline
//js:readonly
func (t Transfer) Get(kind string) string { return js.Value(t).Call("getData", kind).String() }

// Set adds data in a dragstart, copy, or cut event. The last two also need PreventDefault.
//
//js:inline
func (t Transfer) Set(kind, value string) { js.Value(t).Call("setData", kind, value) }

// Files returns the files that are dropped or pasted.
//
//js:readonly
func (t Transfer) Files() []File { return files(js.Value(t).Get("files")) }

// Element is an element on the page.
type Element js.Value

// ByID returns the element with an ID.
//
//js:readonly
func ByID(id string) (el Element, ok bool) {
	return found(js.Global().Get("document").Call("getElementById", id))
}

//js:readonly
func found(v js.Value) (el Element, ok bool) { return Element(v), !v.IsNull() }

// Create returns a new element that is not on the page.
//
//js:inline
func Create(name string) Element {
	return Element(js.Global().Get("document").Call("createElement", name))
}

// Equal reports whether both are the same element. Go does not allow == for them.
//
//js:inline
//js:readonly
func (e Element) Equal(other Element) bool { return js.Value(e).Equal(js.Value(other)) }

// Matches reports whether a CSS selector selects the element.
//
//js:inline
//js:readonly
func (e Element) Matches(selector string) bool { return js.Value(e).Call("matches", selector).Bool() }

// Closest returns the element itself or the nearest one around it that a CSS selector selects.
//
//js:readonly
func (e Element) Closest(selector string) (el Element, ok bool) {
	return found(js.Value(e).Call("closest", selector))
}

// Find returns the first element inside that a CSS selector selects.
//
//js:readonly
func (e Element) Find(selector string) (el Element, ok bool) {
	return found(js.Value(e).Call("querySelector", selector))
}

// Attr returns the value of an attribute.
//
//js:readonly
func (e Element) Attr(name string) (value string, ok bool) {
	v := js.Value(e).Call("getAttribute", name)
	if v.IsNull() {
		return "", false
	}
	return v.String(), true
}

//js:inline
func (e Element) SetAttr(name, value string) { js.Value(e).Call("setAttribute", name, value) }

//js:inline
func (e Element) RemoveAttr(name string) { js.Value(e).Call("removeAttribute", name) }

// Text returns the text of an element and of those inside.
//
//js:inline
//js:readonly
func (e Element) Text() string { return js.Value(e).Get("textContent").String() }

// SetText replaces everything in an element with text.
//
//js:inline
func (e Element) SetText(s string) { js.Value(e).Set("textContent", s) }

// HTML returns the content of an element as HTML.
//
//js:inline
//js:readonly
func (e Element) HTML() string { return js.Value(e).Get("innerHTML").String() }

// SetHTML replaces everything in an element with HTML, but only with what s allows. It panics in browsers without the
// Sanitizer API.
func (e Element) SetHTML(html string, s Sanitizer) {
	js.Value(e).Call("setHTML", html, meta.Object(map[string]any{"sanitizer": meta.Object(map[string]any{
		"elements":                    js.ValueOf(s.Elements),
		"replaceWithChildrenElements": js.ValueOf(s.Unwrap),
		"attributes":                  js.ValueOf(s.Attributes),
	})}))
}

// Bounds returns where the element is.
//
//js:readonly
func (e Element) Bounds() Rect {
	r := js.Value(e).Call("getBoundingClientRect")
	return Rect{r.Get("left").Float(), r.Get("top").Float(), r.Get("width").Float(), r.Get("height").Float()}
}

// ScrollIntoView scrolls everything around the element so that it can be seen.
//
//js:inline
func (e Element) ScrollIntoView(o ScrollOptions) {
	js.Value(e).Call("scrollIntoView", meta.Object(map[string]any{
		"block":    meta.OmitZero(o.Block),
		"inline":   meta.OmitZero(o.Inline),
		"behavior": meta.OmitZero(o.Behavior),
	}))
}

//js:inline
func (e Element) Focus() { js.Value(e).Call("focus") }

// Select selects the text of an input.
//
//js:inline
func (e Element) Select() { js.Value(e).Call("select") }

//js:inline
//js:readonly
func (e Element) Value() string { return js.Value(e).Get("value").String() }

// SetValue changes the value of an input. The page only gets an event about it with Trigger("input").
//
//js:inline
func (e Element) SetValue(s string) { js.Value(e).Set("value", s) }

//js:inline
//js:readonly
func (e Element) Checked() bool { return js.Value(e).Get("checked").Bool() }

// Type returns the type of an input or button, such as text.
//
//js:inline
//js:readonly
func (e Element) Type() string { return js.Value(e).Get("type").String() }

// ValidationMessage returns what the browser would say about the value of an input, or an empty string if it is valid.
//
//js:inline
//js:readonly
func (e Element) ValidationMessage() string {
	return js.Value(e).Get("validationMessage").String()
}

// SetCustomValidity tells the browser what else is wrong with an input. An empty string means that nothing is.
//
//js:inline
func (e Element) SetCustomValidity(s string) { js.Value(e).Call("setCustomValidity", s) }

// Files returns the files that the user chose in an input.
//
//js:readonly
func (e Element) Files() []File { return files(js.Value(e).Get("files")) }

// Form returns the form that an input or button belongs to.
//
//js:readonly
func (e Element) Form() (form Element, ok bool) { return found(js.Value(e).Get("form")) }

// RequestSubmit sends a form as if the user had pressed its button. The browser checks it first, and it gets the event
// submit.
//
//js:inline
func (e Element) RequestSubmit() { js.Value(e).Call("requestSubmit") }

// ShowModal opens a dialog in front of the page, which cannot be used until it closes. The dialog gets the events
// cancel, if the user presses Escape, and close.
//
//js:inline
func (e Element) ShowModal() { js.Value(e).Call("showModal") }

// Close closes a dialog. Its ReturnValue is then result.
//
//js:inline
func (e Element) Close(result string) { js.Value(e).Call("close", result) }

// ReturnValue returns what a dialog was closed with, which is the value of the button if a form with the method
// "dialog" closed it. After Escape, it is still the one from before.
//
//js:inline
//js:readonly
func (e Element) ReturnValue() string { return js.Value(e).Get("returnValue").String() }

// On calls f for each event with a name, until stop is called. Frameworks have their own way to do this for elements
// that they render.
func (e Element) On(name string, f func(e Event)) (stop func()) { return listen(js.Value(e), name, f) }

// OnDocument calls f for each event of the document with a name, until stop is called.
func OnDocument(name string, f func(e Event)) (stop func()) {
	return listen(js.Global().Get("document"), name, f)
}

// OnWindow calls f for each event of the window with a name, until stop is called. It also gets most events of
// elements, such as keydown.
func OnWindow(name string, f func(e Event)) (stop func()) { return listen(js.Global(), name, f) }

func listen(target js.Value, name string, f func(e Event)) (stop func()) {
	handler := js.FuncOf(func(_ js.Value, args []js.Value) any {
		go f(Event(args[0]))
		return nil
	})
	target.Call("addEventListener", name, handler)
	return func() { target.Call("removeEventListener", name, handler) }
}

// Trigger sends an event without a detail to an element and those around it, such as input after SetValue.
func (e Element) Trigger(name string) {
	js.Value(e).Call("dispatchEvent", js.Global().Get("Event").New(name, meta.Object(map[string]any{"bubbles": true})))
}

// Dispatch sends an event to an element and those around it, and returns after their handlers have started. It reports
// whether none of them called PreventDefault before it waited for something. Handlers get detail with Detail.
func Dispatch[T any](el Element, name string, detail T) bool {
	options := meta.Object(map[string]any{"bubbles": true, "cancelable": true, "detail": js.ValueOf(detail)})
	return js.Value(el).Call("dispatchEvent", js.Global().Get("CustomEvent").New(name, options)).Bool()
}

// Detail returns the detail of an event from Dispatch, which must have the type T. Other JavaScript can only use
// strings, numbers, and booleans.
//
//js:inline
//js:readonly
func Detail[T any](e Event) T { return meta.As[T](js.Value(e).Get("detail")) }

// File is a file that the user chose. Package fetch can send it.
type File js.Value

//js:readonly
func files(list js.Value) []File {
	var files []File
	for i := range list.Length() {
		files = append(files, File(list.Index(i)))
	}
	return files
}

//js:inline
//js:readonly
func (f File) Name() string { return js.Value(f).Get("name").String() }

// Size returns the number of bytes.
//
//js:inline
//js:readonly
func (f File) Size() int { return js.Value(f).Get("size").Int() }

// Type returns the media type that the browser guessed from the name, or an empty string.
//
//js:inline
//js:readonly
func (f File) Type() string { return js.Value(f).Get("type").String() }

// Range is a part of the page, such as what the user has selected. It follows changes of the page.
type Range js.Value

// Selection returns what the user has selected. Without a selection, it is the empty range where the caret is, if there
// is one.
func Selection() (r Range, ok bool) {
	s := js.Global().Call("getSelection")
	if s.Get("rangeCount").Int() == 0 {
		return Range(js.Null()), false
	}
	return Range(s.Call("getRangeAt", 0).Call("cloneRange")), true
}

// Content returns the range of everything in an element.
func (e Element) Content() Range {
	r := js.Global().Get("document").Call("createRange")
	r.Call("selectNodeContents", js.Value(e))
	return Range(r)
}

// In reports whether all of the range is in an element.
//
//js:inline
//js:readonly
func (r Range) In(el Element) bool {
	return js.Value(el).Call("contains", js.Value(r).Get("commonAncestorContainer")).Bool()
}

// CollapseToEnd makes the range empty, at the place where it ends.
//
//js:inline
func (r Range) CollapseToEnd() { js.Value(r).Call("collapse", false) }

// Select makes the range what the user has selected, or puts the caret there if it is empty. An editor needs the focus
// first.
func (r Range) Select() {
	s := js.Global().Call("getSelection")
	s.Call("removeAllRanges")
	s.Call("addRange", js.Value(r))
}

// ExecCommand changes the text that is selected in an editor, such as with bold, and reports whether it could. The user
// can undo it. value is only for some commands, such as insertHTML, which does not check its HTML.
//
// Browsers do not do the same in all details, and call this deprecated, but have nothing else that can be undone.
//
//js:inline
func ExecCommand(name, value string) bool {
	return js.Global().Get("document").Call("execCommand", name, false, value).Bool()
}

// Storage keeps strings for a site.
type Storage js.Value

// LocalStorage is shared by all tabs of a site, and stays when the browser is closed.
//
//js:inline
func LocalStorage() Storage { return Storage(js.Global().Get("localStorage")) }

// SessionStorage is only for this tab, and stays until it is closed.
//
//js:inline
func SessionStorage() Storage { return Storage(js.Global().Get("sessionStorage")) }

// Get returns the value of a key.
func (s Storage) Get(key string) (value string, ok bool) {
	v := js.Value(s).Call("getItem", key)
	if v.IsNull() {
		return "", false
	}
	return v.String(), true
}

// Set changes the value of a key. It fails if there is no more space.
func (s Storage) Set(key, value string) error {
	return try(func() { js.Value(s).Call("setItem", key, value) })
}

//js:inline
func (s Storage) Remove(key string) { js.Value(s).Call("removeItem", key) }

// OnChange calls f if another tab changes or removes the value of a key, until stop is called.
func (s Storage) OnChange(key string, f func(value string, ok bool)) (stop func()) {
	return OnWindow("storage", func(e Event) {
		v := js.Value(e)
		// There is no key if everything was removed.
		if !v.Get("storageArea").Equal(js.Value(s)) || !v.Get("key").IsNull() && v.Get("key").String() != key {
			return
		}
		value := v.Get("newValue")
		if value.IsNull() {
			go f("", false)
		} else {
			go f(value.String(), true)
		}
	})
}

// try returns the exception of f as an error.
func try(f func()) (err error) {
	defer func() {
		if e, ok := recover().(error); ok {
			err = e
		}
	}()
	f()
	return nil
}

// EventSource gets events from a server. It connects again by itself. Its events are open, error, and those that the
// server sends, which are called message unless it says otherwise.
type EventSource js.Value

//js:inline
func NewEventSource(url string) EventSource {
	return EventSource(js.Global().Get("EventSource").New(url))
}

// On calls f for each event with a name, until stop is called. Event.Data has the text.
func (s EventSource) On(name string, f func(e Event)) (stop func()) {
	return listen(js.Value(s), name, f)
}

//js:inline
func (s EventSource) Close() { js.Value(s).Call("close") }

// WriteClipboard copies text. Browsers only allow it soon after the user did something, and only with HTTPS or on
// localhost.
func WriteClipboard(text string) error {
	var written meta.Promise[js.Value]
	if err := try(func() {
		written = meta.As[meta.Promise[js.Value]](js.Global().Get("navigator").Get("clipboard").Call("writeText", text))
	}); err != nil {
		return err
	}
	_, err := meta.Await(written)
	return err
}

// Location returns a copy of the URL of the page.
//
//js:inline
func Location() weburl.URL {
	return weburl.URL(js.Global().Get("URL").New(js.Global().Get("location").Get("href")))
}

// Hidden reports whether the user cannot see the page, such as because of another tab.
//
//js:inline
//js:readonly
func Hidden() bool { return js.Global().Get("document").Get("hidden").Bool() }

// Confirm asks the user a question with OK and Cancel. The page stops until there is an answer.
//
//js:inline
func Confirm(text string) bool { return js.Global().Call("confirm", text).Bool() }

// AskToNotify asks the user if the site can use Notify, unless they have answered before.
func AskToNotify() bool {
	n := js.Global().Get("Notification")
	if n.IsUndefined() {
		return false
	}
	answer, err := meta.Await(meta.As[meta.Promise[js.Value]](n.Call("requestPermission")))
	return err == nil && answer.String() == "granted"
}

// Notify shows a notification of the system. It fails in browsers that only let service workers do this, which most on
// phones do. Nothing happens if the user has not allowed it.
func Notify(title, body string) error {
	return try(func() {
		js.Global().Get("Notification").New(title, meta.Object(map[string]any{"body": meta.OmitZero(body)}))
	})
}
