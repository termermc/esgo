//go:build js

package kwy

import (
	"encoding/json"
	"errors"
	"syscall/js"
	"time"
)

// Island nodes that the browser renders are ordinary components.
type islandSpec struct{ when When }

func newIsland[P any](setup func(*Handle[P]) Render, props P) *islandSpec { return nil }

// slot is the children of an island, which are HTML.
type slot struct {
	start, end js.Value
	held       bool // not on the page now
	owner      *IslandRoot
}

// hold takes the slot off the page. Islands in it keep running.
func (s *slot) hold() {
	fragment := newFragment()
	fragment.Set("$part", js.ValueOf(s.owner))
	moveRange(s.start, s.end, fragment, js.Null())
	s.held = true
}

func (p *place) putSlot(m *mounted) {
	s := m.node.slot
	if s.held {
		rescan = true
		s.held = false
	}
	m.el, m.last = s.start, s.end
	p.putRange(s.start, s.end)
}

// IslandRoot is an island on a page. Only generated code uses it.
type IslandRoot struct {
	region
	when, url, name, key, props string // the name is an ID

	root    *mounted // nil until its code has loaded
	slot    *slot
	update  func() // shows the current props and slot
	cancel  func()
	clicks  []js.Value // on its buttons, before it started
	wanted  bool       // it is time to load the code
	stopped bool
}

var (
	islands   []*IslandRoot
	setups    = map[string]func(*IslandRoot){}
	requested = map[string]string{} // URLs of the code of islands
)

// newIslandRoot returns the island at a mark.
func newIslandRoot(mark js.Value) *IslandRoot {
	is := &IslandRoot{}
	is.start = mark
	is.end = endOf(mark)
	is.read()
	mark.Set("$part", js.ValueOf(is))
	return is
}

func (is *IslandRoot) read() {
	f := fields(is.start, 4)
	is.when, is.url, is.name, is.key, is.props = f[0], f[1], f[2], f[3], f[4]
}

// alive reports whether the island is on the page, or in a slot that may return.
func (is *IslandRoot) alive() bool { return !is.stopped && attached(is.start) }

func attached(n js.Value) bool {
	if n.Get("isConnected").Bool() {
		return true
	}
	root := n.Call("getRootNode")
	if root.Get("nodeType").Int() != 11 { // a mark that was removed is its own root
		return false
	}
	owner := root.Get("$part") // see slot.hold
	return !owner.IsUndefined() && asIsland(owner).alive()
}

func (is *IslandRoot) stop() {
	is.stopped = true
	if is.cancel != nil {
		is.cancel()
	}
	if is.root != nil {
		is.root.stop()
	}
}

// begin loads the island's code when it is time.
func (is *IslandRoot) begin() {
	switch When(is.when) {
	case WhenVisible:
		is.cancel = whenVisible(is.start, is.end, is.load)
	case WhenIdle:
		if js.Global().Get("requestIdleCallback").IsUndefined() {
			time.AfterFunc(200*time.Millisecond, func() { is.load() })
		} else {
			js.Global().Call("requestIdleCallback", js.FuncOf(func(js.Value, []js.Value) any {
				is.load()
				return nil
			}))
		}
	default:
		is.load()
	}
}

func (is *IslandRoot) load() {
	if is.stopped || is.root != nil {
		return
	}
	is.wanted = true
	if f := setups[is.name]; f != nil {
		if codeStyles.IsUndefined() {
			f(is)
			return
		}
		go func() {
			await(codeStyles)
			is.load()
		}()
		return
	}
	if is.url == "" || requested[is.name] != "" {
		return
	}
	// Module scripts work with a strict Content-Security-Policy, and only run once.
	requested[is.name] = is.url
	script := document().Call("createElement", "script")
	script.Set("type", "module")
	src := is.url
	if islandURL != nil {
		src = islandURL(is.name)
	}
	script.Set("src", src)
	name := is.name
	listen(script, "error", func(js.Value) {
		delete(requested, name) // the next island tries again
		logError(errors.New("the code of island " + name + " did not load"))
	})
	document().Get("head").Call("append", script)
}

// changed reports whether HTML is from another version of the app than the code
// that this page has already loaded.
func (is *IslandRoot) changed() bool {
	url := requested[is.name]
	return url != "" && url != is.url
}

// Register tells how to start an island, given its ID. Only generated code calls it.
func Register(name string, setup func(*IslandRoot)) {
	setups[name] = setup
	for _, is := range islands {
		if is.name == name && is.wanted {
			is.load()
		}
	}
}

// Start connects a component to an island's HTML. Only generated code calls
// it.
func (is *IslandRoot) Start[P any](setup func(*Handle[P]) Render) {
	is.update = func() {
		props := new(P)
		if err := json.Unmarshal([]byte(is.props), props); err != nil {
			logError(err)
			return
		}
		n := newComponent(setup, props)
		if is.slot != nil {
			n.kids = []Node{{tag: slotTag, slot: is.slot}}
		}
		is.show(n)
	}
	is.slot = is.takeSlot()
	is.update()
}

func (is *IslandRoot) show(n Node) {
	first := is.root == nil
	if first {
		is.root = &mounted{region: &is.region, el: js.Null(), last: js.Null()}
	}
	protect(func() {
		if first {
			p := is.place(true)
			is.root.kids = []*mounted{p.add(is.root, n)}
			p.clear()
		} else {
			is.place(false).kids(is.root, []Node{n})
		}
	})
	start()
	if first {
		is.catchUp()
	}
}

// takeSlot returns the slot in the island's HTML, or nil. If the island does not
// show it, it is in a template at the end.
func (is *IslandRoot) takeSlot() *slot {
	last := is.end.Get("previousSibling")
	if isElement(last) && last.Call("matches", "template[data-children]").Bool() {
		last.Call("remove")
		start := last.Get("content").Get("firstChild")
		s := &slot{start: start, end: endOf(start), owner: is}
		s.hold()
		return s
	}
	start := findSlot(is.start.Get("nextSibling"), is.end)
	if start.IsNull() {
		return nil
	}
	return &slot{start: start, end: endOf(start), owner: is}
}

// findSlot returns the start of the first slot between two nodes, or null.
func findSlot(n, end js.Value) js.Value {
	for ; !n.Equal(end); n = n.Get("nextSibling") {
		if marked(n, "s") {
			return n
		}
		if marked(n, "f") {
			n = endOf(n) // a frame's islands have their own slots
		} else if found := findSlot(n.Get("firstChild"), js.Null()); !found.IsNull() {
			return found
		}
	}
	return js.Null()
}

// receive takes the props and slot from new HTML for the same island.
func (is *IslandRoot) receive(from *IslandRoot) {
	props := is.props
	is.start.Set("data", from.start.Get("data"))
	is.read()
	changed := props != is.props
	next := from.takeSlot()
	switch {
	case next == nil:
		changed = changed || is.slot != nil
		is.slot = nil
	case is.slot == nil:
		changed = true
		next.owner = is
		if !next.held {
			next.hold()
		}
		next.start.Get("parentNode").Set("$part", js.ValueOf(is))
		is.slot = next
	default:
		s := is.slot
		morph(s.start.Get("parentNode"), s.start.Get("nextSibling"), s.end, next.start.Get("nextSibling"), next.end)
	}
	if changed {
		is.update()
	}
}

func asIsland(v js.Value) *IslandRoot { return asPointer[IslandRoot](v) }
