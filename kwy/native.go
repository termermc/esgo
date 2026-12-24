//go:build !js

package kwy

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"reflect"
	"runtime"
	"runtime/debug"

	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/esgo/weburl"
	"pkg.termer.net/kwy/dom"
)

// Node is content to render: an element, text, a component, a frame, or a group
// of nodes without an element of its own. Nodes never change after they are
// created. The zero Node is nothing.
type Node struct{ *node }

// node is what a Node points to, or nil for the zero Node. A pointer is cheap to copy into
// a parent, and to use as an Item. Several parents can have the same one, so it must not
// change after the function that created it has returned.
type node struct {
	tag  string // empty for a group or component, or one of the constants
	text string
	*content
}

// content is what text does not have. Much of a page is text, so this saves memory.
type content struct {
	attrs []*attr
	kids  []Node
	rare  *rare // or nil
}

// noContent is that of all text. It must not be changed.
var noContent content

// newNode returns a node that nothing else has. That of text or HTML cannot be changed.
func newNode(tag, text string, kids []Node) Node {
	if tag == textTag || tag == htmlTag {
		return Node{&node{tag, text, &noContent}}
	}
	n := &struct { // one allocation instead of two
		node
		content
	}{node{tag: tag, text: text}, content{kids: kids}}
	n.node.content = &n.content
	return Node{&n.node}
}

func newAttr(name, value string) Item { return &attr{name, value} }

func (a *attr) add(to *Node) { meta.Push(&to.attrs, a) }

// rare has what few nodes have, so that the others are small.
type rare struct {
	key       string
	events    []event
	ref       func(el dom.Element)
	component *component
	frame     *frameSpec
	slot      *slot
}

// extra returns the rare fields, to change them.
func (n *content) extra() *rare {
	if n.rare == nil {
		n.rare = &rare{}
	}
	return n.rare
}

var noRare rare

// getRare returns the rare fields, which must not be changed.
func (n *content) getRare() *rare {
	if n.rare == nil {
		return &noRare
	}
	return n.rare
}

// El returns an element. It copies items, so that the caller can use the slice again, and
// so that the compiler can put it on the stack.
func El(tag string, items ...Item) Node {
	n := newNode(tag, "", nil)
	kids, attrs := 0, 0
	for _, item := range items {
		switch item.(type) {
		case Node:
			kids++
		case *attr:
			attrs++
		}
	}
	if kids > 0 {
		n.kids = make([]Node, 0, kids)
	}
	if attrs > 0 {
		n.attrs = make([]*attr, 0, attrs)
	}
	for _, item := range items {
		switch item := item.(type) {
		case Node:
			n.kids = append(n.kids, item)
		case *attr:
			n.attrs = append(n.attrs, item)
		default:
			item.add(&n)
		}
	}
	return n
}

// instance is a component that is being rendered. There is nothing to update.
type instance struct {
	render   Render
	children Node
}

func (in *instance) update() meta.Promise[struct{}] {
	return meta.Async(func() struct{} { return struct{}{} })
}
func (in *instance) onMounted(f func())  {}
func (in *instance) onCleanup(f func())  {}
func (in *instance) frame() *FrameHandle { panic("kwy: Handle.Frame is only for the browser") }

func keep[P any](in *instance, h *Handle[P]) {}
func setProps[P any](in *instance, props *P) {}

func newest[F any](f F) F { return f }

type slot struct {
	kids []Node
	used bool
}

type islandSpec struct {
	name  string
	when  When
	props func() ([]byte, error)
}

func newIsland[P any](setup func(*Handle[P]) Render, props P) *islandSpec {
	name := runtime.FuncForPC(reflect.ValueOf(setup).Pointer()).Name()
	if s, err := url.PathUnescape(name); err == nil {
		name = s // dots in the last part of a package path are escaped
	}
	return &islandSpec{name: name, when: WhenLoaded, props: func() ([]byte, error) { return json.Marshal(props) }}
}

// FrameHandle is a frame in the browser.
type FrameHandle struct{}

// Reload loads the frame's content again. Islands and components keep their
// state.
//
//js:async
func (f *FrameHandle) Reload() error { panic("kwy: frames are only for the browser") }

// Load shows the content of another URL in the frame. The address bar does not
// change.
//
//js:async
func (f *FrameHandle) Load(src string) error { panic("kwy: frames are only for the browser") }

// Source returns the URL that the frame shows.
func (f *FrameHandle) Source() string { panic("kwy: frames are only for the browser") }

// FrameNamed returns the frame with a name on the page, or nil. It is only for
// the browser.
func FrameNamed(name string) *FrameHandle { panic("kwy: FrameNamed is only for the browser") }

// Page returns the frame that has the whole page. It is only for the browser.
func Page() *FrameHandle { panic("kwy: Page is only for the browser") }

// Navigate goes to another page, as a link does. It is only for the browser.
func Navigate(url string) { panic("kwy: Navigate is only for the browser") }

// ReplaceURL is like Navigate, but the back button skips the current page. It is only for
// the browser.
func ReplaceURL(url string) { panic("kwy: ReplaceURL is only for the browser") }

type values struct{ v url.Values }

func (v values) get(name string) string { return v.v.Get(name) }

func logError(err error) { log.Print("kwy: ", err) }

// panicked returns the error for a recovered value.
func panicked(v any) error {
	if v == http.ErrAbortHandler {
		panic(v)
	}
	if err, ok := v.(error); ok {
		return fmt.Errorf("panic: %w\n%s", err, debug.Stack())
	}
	return fmt.Errorf("panic: %v\n%s", v, debug.Stack())
}

// external reports whether a URL is on another site.
func (c *Context) external(target string) bool {
	host := "localhost"
	if c.native.r != nil {
		host = c.native.r.Host
	}
	url, err := weburl.ParseRef("http://"+host+"/", target)
	if err != nil {
		return false
	}
	// Whether the browser uses HTTPS is not known here, if a proxy handles that.
	base, err := weburl.Parse("http://" + host + "/")
	return err != nil || url.Hostname() != base.Hostname() || port(url) != port(base) || url.Protocol() != "http:" && url.Protocol() != "https:"
}

func port(url weburl.URL) string {
	if p := url.Port(); p != "443" { // others that are the default are already empty
		return p
	}
	return ""
}

type request struct {
	r      *http.Request
	header http.Header
}

// Request returns the HTTP request that the content is for. It is nil if a page
// is being exported. It only exists on a server.
func (c *Context) Request() *http.Request { return c.native.r }

// Header returns the headers of the response, such as to set a cookie. Frames
// inside a page share those of the page, so they must not change them. Unless an
// action sets Cache-Control, only the user's browser may keep the response, and
// must check it again before using it. It only exists on a server.
func (c *Context) Header() http.Header { return c.native.header }
