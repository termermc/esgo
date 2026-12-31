//go:build !js

// Code generated from js.go by "go test ./dom -run TestNative -update". DO NOT EDIT.

package dom

import (
	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/esgo/weburl"
)

const browserOnly = "dom: browser only"

// Event is an event of an element, the document, or the window.
type Event meta.Value

func (e Event) PreventDefault() { panic(browserOnly) }

func (e Event) StopPropagation() { panic(browserOnly) }

// Target returns the element that the handler is on, which JavaScript calls currentTarget. Call it before the handler
// waits for something, because browsers forget it then.
func (e Event) Target() Element { panic(browserOnly) }

// Source returns the element that the event is from, which JavaScript calls target. It is the one that the handler is
// on, or one inside of it.
func (e Event) Source() Element { panic(browserOnly) }

// Key returns the key of a keyboard event, such as Enter.
func (e Event) Key() string { panic(browserOnly) }

// Shift reports whether the Shift key was held during a keyboard or pointer event.
func (e Event) Shift() bool { panic(browserOnly) }

// Ctrl reports whether the Ctrl key was held during a keyboard or pointer event.
func (e Event) Ctrl() bool { panic(browserOnly) }

// Alt reports whether the Alt key was held during a keyboard or pointer event, which is Option on a Mac.
func (e Event) Alt() bool { panic(browserOnly) }

// Meta reports whether the Cmd or Windows key was held during a keyboard or pointer event.
func (e Event) Meta() bool { panic(browserOnly) }

// Composing reports whether a keyboard event is part of writing with an input method. Enter then chooses a word.
func (e Event) Composing() bool { panic(browserOnly) }

// Position returns where in the window a pointer event is, like Element.Bounds.
func (e Event) Position() (x, y float64) { panic(browserOnly) }

// PointerID returns which pointer an event is from, since a screen can be touched with several fingers.
func (e Event) PointerID() int { panic(browserOnly) }

// Data returns the text of a message event, such as those of an EventSource.
func (e Event) Data() string { panic(browserOnly) }

// Dragged returns what a drag event drags.
func (e Event) Dragged() Transfer { panic(browserOnly) }

// Clipboard returns what a paste event pastes, or what a copy or cut event should copy.
func (e Event) Clipboard() Transfer { panic(browserOnly) }

// Transfer is what is dragged or pasted. It can have the same thing in several kinds, which are media types such as
// text/plain, or names that an app makes up. Browsers write kinds in lower case.
type Transfer meta.Value

// Has reports whether there is data of a kind, or files with TransferFiles.
func (t Transfer) Has(kind string) bool { panic(browserOnly) }

// Get returns the data of a kind, or an empty string if there is none. While something is dragged, only the drop event
// can see the data, and others only its kinds.
func (t Transfer) Get(kind string) string { panic(browserOnly) }

// Set adds data in a dragstart, copy, or cut event. The last two also need PreventDefault.
func (t Transfer) Set(kind, value string) { panic(browserOnly) }

// Files returns the files that are dropped or pasted.
func (t Transfer) Files() []File { panic(browserOnly) }

// Element is an element on the page.
type Element meta.Value

// ByID returns the element with an ID.
func ByID(id string) (el Element, ok bool) { panic(browserOnly) }

// Create returns a new element that is not on the page.
func Create(name string) Element { panic(browserOnly) }

// Equal reports whether both are the same element. Go does not allow == for them.
func (e Element) Equal(other Element) bool { panic(browserOnly) }

// Matches reports whether a CSS selector selects the element.
func (e Element) Matches(selector string) bool { panic(browserOnly) }

// Closest returns the element itself or the nearest one around it that a CSS selector selects.
func (e Element) Closest(selector string) (el Element, ok bool) { panic(browserOnly) }

// Find returns the first element inside that a CSS selector selects.
func (e Element) Find(selector string) (el Element, ok bool) { panic(browserOnly) }

// Attr returns the value of an attribute.
func (e Element) Attr(name string) (value string, ok bool) { panic(browserOnly) }

func (e Element) SetAttr(name, value string) { panic(browserOnly) }

func (e Element) RemoveAttr(name string) { panic(browserOnly) }

// Text returns the text of an element and of those inside.
func (e Element) Text() string { panic(browserOnly) }

// SetText replaces everything in an element with text.
func (e Element) SetText(s string) { panic(browserOnly) }

// HTML returns the content of an element as HTML.
func (e Element) HTML() string { panic(browserOnly) }

// SetHTML replaces everything in an element with HTML, but only with what s allows. It panics in browsers without the
// Sanitizer API.
func (e Element) SetHTML(html string, s Sanitizer) { panic(browserOnly) }

// Bounds returns where the element is.
func (e Element) Bounds() Rect { panic(browserOnly) }

// ScrollIntoView scrolls everything around the element so that it can be seen.
func (e Element) ScrollIntoView(o ScrollOptions) { panic(browserOnly) }

func (e Element) Focus() { panic(browserOnly) }

// Select selects the text of an input.
func (e Element) Select() { panic(browserOnly) }

func (e Element) Value() string { panic(browserOnly) }

// SetValue changes the value of an input. The page only gets an event about it with Trigger("input").
func (e Element) SetValue(s string) { panic(browserOnly) }

func (e Element) Checked() bool { panic(browserOnly) }

// Type returns the type of an input or button, such as text.
func (e Element) Type() string { panic(browserOnly) }

// ValidationMessage returns what the browser would say about the value of an input, or an empty string if it is valid.
func (e Element) ValidationMessage() string { panic(browserOnly) }

// SetCustomValidity tells the browser what else is wrong with an input. An empty string means that nothing is.
func (e Element) SetCustomValidity(s string) { panic(browserOnly) }

// Files returns the files that the user chose in an input.
func (e Element) Files() []File { panic(browserOnly) }

// Form returns the form that an input or button belongs to.
func (e Element) Form() (form Element, ok bool) { panic(browserOnly) }

// RequestSubmit sends a form as if the user had pressed its button. The browser checks it first, and it gets the event
// submit.
func (e Element) RequestSubmit() { panic(browserOnly) }

// ShowModal opens a dialog in front of the page, which cannot be used until it closes. The dialog gets the events
// cancel, if the user presses Escape, and close.
func (e Element) ShowModal() { panic(browserOnly) }

// Close closes a dialog. Its ReturnValue is then result.
func (e Element) Close(result string) { panic(browserOnly) }

// ReturnValue returns what a dialog was closed with, which is the value of the button if a form with the method
// "dialog" closed it. After Escape, it is still the one from before.
func (e Element) ReturnValue() string { panic(browserOnly) }

// On calls f for each event with a name, until stop is called. Frameworks have their own way to do this for elements
// that they render.
func (e Element) On(name string, f func(e Event)) (stop func()) { panic(browserOnly) }

// OnDocument calls f for each event of the document with a name, until stop is called.
func OnDocument(name string, f func(e Event)) (stop func()) { panic(browserOnly) }

// OnWindow calls f for each event of the window with a name, until stop is called. It also gets most events of
// elements, such as keydown.
func OnWindow(name string, f func(e Event)) (stop func()) { panic(browserOnly) }

// Trigger sends an event without a detail to an element and those around it, such as input after SetValue.
func (e Element) Trigger(name string) { panic(browserOnly) }

// Dispatch sends an event to an element and those around it, and returns after their handlers have started. It reports
// whether none of them called PreventDefault before it waited for something. Handlers get detail with Detail.
func Dispatch[T any](el Element, name string, detail T) bool { panic(browserOnly) }

// Detail returns the detail of an event from Dispatch, which must have the type T. Other JavaScript can only use
// strings, numbers, and booleans.
func Detail[T any](e Event) T { panic(browserOnly) }

// File is a file that the user chose. Package fetch can send it.
type File meta.Value

func (f File) Name() string { panic(browserOnly) }

// Size returns the number of bytes.
func (f File) Size() int { panic(browserOnly) }

// Type returns the media type that the browser guessed from the name, or an empty string.
func (f File) Type() string { panic(browserOnly) }

// Range is a part of the page, such as what the user has selected. It follows changes of the page.
type Range meta.Value

// Selection returns what the user has selected. Without a selection, it is the empty range where the caret is, if there
// is one.
func Selection() (r Range, ok bool) { panic(browserOnly) }

// Content returns the range of everything in an element.
func (e Element) Content() Range { panic(browserOnly) }

// In reports whether all of the range is in an element.
func (r Range) In(el Element) bool { panic(browserOnly) }

// CollapseToEnd makes the range empty, at the place where it ends.
func (r Range) CollapseToEnd() { panic(browserOnly) }

// Select makes the range what the user has selected, or puts the caret there if it is empty. An editor needs the focus
// first.
func (r Range) Select() { panic(browserOnly) }

// ExecCommand changes the text that is selected in an editor, such as with bold, and reports whether it could. The user
// can undo it. value is only for some commands, such as insertHTML, which does not check its HTML.
//
// Browsers do not do the same in all details, and call this deprecated, but have nothing else that can be undone.
func ExecCommand(name, value string) bool { panic(browserOnly) }

// Storage keeps strings for a site.
type Storage meta.Value

// LocalStorage is shared by all tabs of a site, and stays when the browser is closed.
func LocalStorage() Storage { panic(browserOnly) }

// SessionStorage is only for this tab, and stays until it is closed.
func SessionStorage() Storage { panic(browserOnly) }

// Get returns the value of a key.
func (s Storage) Get(key string) (value string, ok bool) { panic(browserOnly) }

// Set changes the value of a key. It fails if there is no more space.
func (s Storage) Set(key, value string) error { panic(browserOnly) }

func (s Storage) Remove(key string) { panic(browserOnly) }

// OnChange calls f if another tab changes or removes the value of a key, until stop is called.
func (s Storage) OnChange(key string, f func(value string, ok bool)) (stop func()) {
	panic(browserOnly)
}

// EventSource gets events from a server. It connects again by itself. Its events are open, error, and those that the
// server sends, which are called message unless it says otherwise.
type EventSource meta.Value

func NewEventSource(url string) EventSource { panic(browserOnly) }

// On calls f for each event with a name, until stop is called. Event.Data has the text.
func (s EventSource) On(name string, f func(e Event)) (stop func()) { panic(browserOnly) }

func (s EventSource) Close() { panic(browserOnly) }

// WriteClipboard copies text. Browsers only allow it soon after the user did something, and only with HTTPS or on
// localhost.
func WriteClipboard(text string) error { panic(browserOnly) }

// Location returns a copy of the URL of the page.
func Location() weburl.URL { panic(browserOnly) }

// Hidden reports whether the user cannot see the page, such as because of another tab.
func Hidden() bool { panic(browserOnly) }

// Confirm asks the user a question with OK and Cancel. The page stops until there is an answer.
func Confirm(text string) bool { panic(browserOnly) }

// AskToNotify asks the user if the site can use Notify, unless they have answered before.
func AskToNotify() bool { panic(browserOnly) }

// Notify shows a notification of the system. It fails in browsers that only let service workers do this, which most on
// phones do. Nothing happens if the user has not allowed it.
func Notify(title, body string) error { panic(browserOnly) }
