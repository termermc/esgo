//go:build js

package ui

import (
	"context"
	"encoding/json"
	"errors"
	"syscall/js"

	"pkg.termer.net/esgo/examples/dom"
	"pkg.termer.net/esgo/meta"
)

// mounted is a node that is on the page.
type mounted struct {
	node      Node
	parent    *mounted
	el        js.Value // null for a group or component
	kids      []*mounted
	listeners map[string]*listener
	in        *instance
}

// instance is a component that is on the page.
type instance struct {
	at      *mounted
	setup   js.Value // the function that created it
	handle  js.Value // a *Handle[P]
	given   js.Value // the props from its parent
	render  Render
	mounted []func() // to run once it is on the page
	cleanup []func()
	started bool
	dirty   bool // in queue
	removed bool
}

func (in *instance) onMounted(f func()) {
	if in.started {
		f()
		return
	}
	meta.Push(&in.mounted, f)
}

func (in *instance) onCleanup(f func()) { meta.Push(&in.cleanup, f) }

func keep[P any](in *instance, h *Handle[P]) { in.handle = js.ValueOf(h) }

// setProps is only called for an instance of the component that props are for.
func setProps[P any](in *instance, props *P) {
	meta.As[*Handle[P]](in.handle).props = props
}

var (
	queue   []*instance // to render again
	flushed meta.Promise[struct{}]
	added   []*instance // on the page, but not started
)

func (in *instance) update() meta.Promise[struct{}] {
	if len(queue) == 0 {
		// Wait, so that several updates in a row only render once.
		start := js.Global().Get("Promise").Call("resolve")
		flushed = meta.As[meta.Promise[struct{}]](start.Call("then", js.FuncOf(func(js.Value, []js.Value) any {
			flush()
			return nil
		})))
	}
	if !in.dirty {
		in.dirty = true
		meta.Push(&queue, in)
	}
	return flushed
}

func flush() {
	list := queue
	queue = nil
	for _, in := range list {
		if in.dirty && !in.removed {
			m := in.at
			p := &place{parent: m.container(), next: m.first()}
			if p.next.IsNull() {
				p.next = m.after()
			}
			p.render(m)
		}
	}
	start()
}

// start runs Mounted functions, now that their components are on the page.
func start() {
	list := added
	added = nil
	for _, in := range list {
		in.started = true
		for _, f := range in.mounted {
			f()
		}
	}
}

// first returns the first DOM node of m, or null if it has none.
func (m *mounted) first() js.Value {
	if !m.el.IsNull() {
		return m.el
	}
	for _, kid := range m.kids {
		if el := kid.first(); !el.IsNull() {
			return el
		}
	}
	return js.Null()
}

// after returns the DOM node after m, or null if it is the last one.
func (m *mounted) after() js.Value {
	p := m.parent
	if p == nil {
		return js.Null()
	}
	found := false
	for _, kid := range p.kids {
		if kid == m {
			found = true
		} else if found {
			if el := kid.first(); !el.IsNull() {
				return el
			}
		}
	}
	if !p.el.IsNull() {
		return js.Null()
	}
	return p.after()
}

// container returns the DOM node that m is in.
func (m *mounted) container() js.Value {
	for p := m.parent; p != nil; p = p.parent {
		if !p.el.IsNull() {
			return p.el
		}
	}
	return js.Null()
}

// place is where the next DOM node goes: in parent, before next.
type place struct {
	parent, next js.Value
	hydrate      bool // use the nodes that are already there
}

func (p *place) put(el js.Value) {
	if el.Equal(p.next) {
		p.next = el.Get("nextSibling")
	} else {
		p.parent.Call("insertBefore", el, p.next)
	}
}

// add puts a new node on the page.
func (p *place) add(parent *mounted, n Node) *mounted {
	m := &mounted{node: n, parent: parent, el: js.Null()}
	switch {
	case n.component != nil:
		m.in = &instance{at: m}
		m.in.setup = newest(js.ValueOf(n.component.setup))
		n.component.start(m.in)
		m.in.given = m.in.handle.Get("props")
		p.render(m)
		meta.Push(&added, m.in)
	case n.tag == "":
		p.kids(m, n.kids)
	case n.tag == "#text":
		m.el = p.text(n.text)
		p.put(m.el)
	default:
		el := p.next
		reuse := p.hydrate && !el.IsNull() && el.Get("localName").Equal(js.ValueOf(n.tag))
		if !reuse {
			el = js.Global().Get("document").Call("createElement", n.tag)
			for _, a := range n.attrs {
				el.Call("setAttribute", a.name, a.value)
			}
		}
		m.el = el
		m.listen(n.events)
		inside := &place{parent: el, next: el.Get("firstChild"), hydrate: reuse}
		inside.kids(m, n.kids)
		inside.clear()
		p.put(el)
		if n.ref != nil {
			n.ref(meta.As[dom.Element](el))
		}
	}
	return m
}

// text returns a text node. Text that is next to other text in a component is a
// single node in HTML, so it is split.
func (p *place) text(s string) js.Value {
	if p.hydrate && s != "" && !p.next.IsNull() && p.next.Get("nodeType").Int() == 3 {
		data := js.ValueOf(s)
		if p.next.Get("data").Call("startsWith", s).Bool() {
			if p.next.Get("length").Int() > data.Length() {
				p.next.Call("splitText", data.Length())
			}
			return p.next
		}
	}
	return js.Global().Get("document").Call("createTextNode", s)
}

// clear removes the DOM nodes that are left.
func (p *place) clear() {
	for !p.next.IsNull() {
		el := p.next
		p.next = el.Get("nextSibling")
		el.Call("remove")
	}
}

// render renders the component at m.
func (p *place) render(m *mounted) {
	m.in.dirty = false
	p.kids(m, []Node{m.in.render()})
}

// change turns m into n, which is the same kind of node.
func (p *place) change(m *mounted, n Node) {
	old := m.node
	m.node = n
	switch {
	case n.component != nil:
		m.in.receive(n)
		p.render(m)
	case n.tag == "":
		p.kids(m, n.kids)
	case n.tag == "#text":
		if n.text != old.text {
			m.el.Set("data", n.text)
		}
		p.put(m.el)
	default:
		m.setAttrs(old.attrs, n.attrs)
		m.listen(n.events)
		inside := &place{parent: m.el, next: m.el.Get("firstChild")}
		inside.kids(m, n.kids)
		p.put(m.el)
	}
}

func same(a, b Node) bool {
	if a.tag != b.tag || a.key != b.key || (a.component == nil) != (b.component == nil) {
		return false
	}
	return a.component == nil || newest(js.ValueOf(a.component.setup)).Equal(newest(js.ValueOf(b.component.setup)))
}

// kids changes what is inside m to nodes. Nodes with a key are matched to the old
// ones by key, and others by their order.
func (p *place) kids(m *mounted, nodes []Node) {
	keyed := map[any]*mounted{}
	var rest []*mounted
	for _, kid := range m.kids {
		if kid.node.key != nil {
			keyed[kid.node.key] = kid
		} else {
			rest = append(rest, kid)
		}
	}
	olds := make([]*mounted, len(nodes))
	used := map[*mounted]bool{}
	at := 0
	for i, n := range nodes {
		var old *mounted
		if n.key != nil {
			old = keyed[n.key]
		} else if at < len(rest) {
			old = rest[at]
			at++
		}
		if old != nil && !used[old] && same(old.node, n) && !old.replaced() {
			olds[i] = old
			used[old] = true
		}
	}
	for _, kid := range m.kids {
		if !used[kid] {
			p.remove(kid)
			kid.stop()
		}
	}
	var kids []*mounted
	for i, n := range nodes {
		kid := olds[i]
		if kid != nil {
			p.change(kid, n)
		} else {
			kid = p.add(m, n)
		}
		kids = append(kids, kid)
	}
	m.kids = kids
}

// remove removes the DOM nodes of m from the page.
func (p *place) remove(m *mounted) {
	if m.el.IsNull() {
		for _, kid := range m.kids {
			p.remove(kid)
		}
		return
	}
	if m.el.Equal(p.next) {
		p.next = m.el.Get("nextSibling")
	}
	m.el.Call("remove")
}

// stop ends the components and handlers in m.
func (m *mounted) stop() {
	for _, kid := range m.kids {
		kid.stop()
	}
	for _, l := range m.listeners {
		l.stop()
	}
	if m.in != nil {
		m.in.removed = true
		for _, f := range m.in.cleanup {
			f()
		}
	}
}

func (m *mounted) setAttrs(old, attrs []attr) {
	was := map[string]string{}
	for _, a := range old {
		was[a.name] = a.value
	}
	for _, a := range attrs {
		if v, ok := was[a.name]; !ok || v != a.value {
			m.el.Call("setAttribute", a.name, a.value)
			if a.name == "value" {
				// The attribute has no effect after someone types.
				m.el.Set("value", a.value)
			}
		}
		delete(was, a.name)
	}
	for name := range was {
		m.el.Call("removeAttribute", name)
	}
}

// listener calls the latest handler for an event of an element.
type listener struct {
	f      Handler // nil if there is none now
	cancel context.CancelFunc
}

func (l *listener) stop() {
	if l.cancel != nil {
		l.cancel()
	}
}

func (m *mounted) listen(events []event) {
	if m.listeners == nil {
		if len(events) == 0 {
			return
		}
		m.listeners = map[string]*listener{}
	}
	for _, l := range m.listeners {
		l.f = nil
	}
	for _, e := range events {
		l := m.listeners[e.name]
		if l == nil {
			l = &listener{}
			m.listeners[e.name] = l
			m.el.Call("addEventListener", e.name, js.FuncOf(func(_ js.Value, args []js.Value) any {
				if l.f != nil {
					l.stop()
					ctx, cancel := context.WithCancel(context.Background())
					l.cancel = cancel
					go l.f(ctx, meta.As[dom.Event](args[0]))
				}
				return nil
			}))
		}
		l.f = e.f
	}
}

// Submit sends a mutation to the server, and updates Props with the response. It
// does not render again.
func (h *Handle[P]) Submit(method, url string) error {
	res, err := meta.TryAwait(meta.As[meta.Promise[js.Value]](js.Global().Call("fetch", url, meta.Object(map[string]string{"method": method}))))
	if err != nil {
		return err
	}
	if !res.Get("ok").Bool() {
		return errors.New("the server responded with " + res.Get("status").Call("toString").String())
	}
	text, err := meta.TryAwait(meta.As[meta.Promise[string]](res.Call("text")))
	if err != nil {
		return err
	}
	props := new(P)
	if err := json.Unmarshal([]byte(text), props); err != nil {
		return err
	}
	h.props = props
	return nil
}

// Root is a component that was put on the page.
type Root struct{ m *mounted }

// Mount replaces what is in an element with a component.
func Mount[P any](el dom.Element, setup func(*Handle[P]) Render, props P) *Root {
	return mount(el, Component(setup, props), false)
}

// Hydrate is like Mount, but keeps the HTML that the server rendered for the same
// component and props. Elements and text that differ are replaced, but attributes
// are not checked.
func Hydrate[P any](el dom.Element, setup func(*Handle[P]) Render, props P) *Root {
	return mount(el, Component(setup, props), true)
}

func mount(el dom.Element, n Node, hydrate bool) *Root {
	in := js.Value(el)
	root := &mounted{el: in}
	p := &place{parent: in, next: in.Get("firstChild"), hydrate: hydrate}
	if !hydrate {
		p.clear()
	}
	root.kids = []*mounted{p.add(root, n)}
	p.clear()
	start()
	meta.Push(&roots, root)
	return &Root{root}
}

var (
	roots      []*mounted
	latest     js.Value // the arguments of Refresh, or undefined
	stale      js.Value
	refreshing bool
)

// Refresh renders everything on the page again, after functions of the program
// were replaced. newest returns the newest version of a function. outdated reports
// whether a component must start again, given its function and the render function
// that it returned. Other components keep their state.
func Refresh(newest, outdated js.Value) {
	latest = newest
	stale = outdated
	refreshing = true
	for _, m := range roots {
		if len(m.kids) > 0 {
			p := &place{parent: m.el, next: m.el.Get("firstChild")}
			p.kids(m, []Node{m.kids[0].node})
		}
	}
	refreshing = false
	start()
}

func newest(f js.Value) js.Value {
	if latest.IsUndefined() {
		return f
	}
	return latest.Invoke(f)
}

func current[F any](f F) F { return meta.As[F](newest(js.ValueOf(f))) }

// replaced reports whether m is a component that must start again.
func (m *mounted) replaced() bool {
	return m.in != nil && !stale.IsUndefined() && stale.Invoke(m.in.setup, m.in.render).Bool()
}

// receive gives new props to a component.
func (in *instance) receive(n Node) {
	was, given := in.handle.Get("props"), in.given
	n.component.update(in)
	in.given = in.handle.Get("props")
	if refreshing {
		// The parent may only render again because of Refresh. Then props from
		// Submit are newer.
		json := js.Global().Get("JSON")
		if json.Call("stringify", given).Equal(json.Call("stringify", in.given)) {
			in.handle.Set("props", was)
		}
	}
}

// Remove removes the component.
func (r *Root) Remove() {
	p := &place{parent: r.m.el, next: js.Null()}
	p.kids(r.m, nil)
	var left []*mounted
	for _, m := range roots {
		if m != r.m {
			left = append(left, m)
		}
	}
	roots = left
}
