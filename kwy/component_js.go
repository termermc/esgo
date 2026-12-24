//go:build js

package kwy

import (
	"context"
	"errors"
	"strings"
	"syscall/js"
	"time"

	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/kwy/dom"
)

// Node is content to render: an element, text, a component, a frame, or a group
// of nodes without an element of its own. Nodes never change after they are
// created. The zero Node is nothing.
//
//js:ref
type Node struct {
	tag       string // empty for a group or component, or one of the constants
	text      string
	key       string
	attrs     []attr
	events    []event
	ref       func(el dom.Element)
	kids      []Node
	component *component
	frame     *frameSpec
	slot      *slot
}

// newNode returns a node that nothing else has.
//
//js:inline
func newNode(tag, text string, kids []Node) Node { return Node{tag: tag, text: text, kids: kids} }

//js:inline
func newAttr(name, value string) Item { return attr{name, value} }

func (a attr) add(to *Node) { meta.Push(&to.attrs, a) }

// extra returns where the fields are that few nodes have. Outside of the browser, this is
// not the node itself.
//
//js:inline
func (n *Node) extra() *Node { return n }

// El returns an element.
//
//js:readonly
func El(tag string, items ...Item) Node {
	n := Node{tag: tag}
	for _, item := range items {
		item.add(&n)
	}
	return n
}

// region is a range of DOM nodes that Kwy controls, between two comments.
type region struct {
	start, end js.Value
	frame      *FrameHandle // that it is in, or that it is
}

func (r *region) parent() js.Value { return r.start.Get("parentNode") }

// place returns the place at the start of the region.
func (r *region) place(hydrate bool) *place {
	return &place{parent: r.parent(), next: r.start.Get("nextSibling"), end: r.end, hydrate: hydrate}
}

// mounted is a node that is on the page.
type mounted struct {
	node      Node
	parent    *mounted
	region    *region  // set for a root, which has no parent
	el        js.Value // the first DOM node, or null for a group, component, or root
	last      js.Value // the last DOM node of a frame or slot, or null
	kids      []*mounted
	listeners map[string]*listener
	in        *instance
	frame     *FrameHandle
}

// instance is a component that is on the page.
type instance struct {
	at       *mounted
	setup    js.Value // the function that created it
	handle   js.Value // a *Handle[P]
	children Node
	render   Render
	mounted  []func() // to run once it is on the page
	cleanup  []func()
	started  bool
	dirty    bool // in queue
	task     int  // when it last rendered
	renders  int  // in that task
	removed  bool
}

func (in *instance) onMounted(f func()) {
	if in.started {
		f()
		return
	}
	meta.Push(&in.mounted, f)
}

func (in *instance) onCleanup(f func()) { meta.Push(&in.cleanup, f) }

func (in *instance) frame() *FrameHandle { return in.at.root().frame }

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
		render := js.FuncOf(func(js.Value, []js.Value) any {
			flush()
			return nil
		})
		flushed = meta.As[meta.Promise[struct{}]](start.Call("then", js.FuncOf(func(js.Value, []js.Value) any {
			if exists(codeStyles) {
				return codeStyles.Call("then", render)
			}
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
		if !in.dirty || in.removed {
			continue
		}
		in.dirty = false
		if in.loops() {
			logError(errors.New("a component was stopped, because it renders again and again without a pause"))
			continue
		}
		protect(func() {
			m := in.at
			p := &place{parent: m.container(), next: m.first(), end: js.Null()}
			if p.next.IsNull() {
				p.next = m.after()
			}
			p.render(m)
		})
	}
	start()
}

// maxRenders is how often a component can render before the browser can do
// something else.
const maxRenders = 100

var (
	task   int // increases when the browser had time for something else
	inTask bool
)

func (in *instance) loops() bool {
	if !inTask {
		inTask = true
		time.AfterFunc(0, func() {
			inTask = false
			task++
		})
	}
	if in.task != task {
		in.task = task
		in.renders = 0
	}
	in.renders++
	return in.renders > maxRenders
}

// start runs Mounted functions, now that their components are on the page.
func start() {
	list := added
	added = nil
	for _, in := range list {
		if in.removed {
			continue
		}
		in.started = true
		for _, f := range in.mounted {
			protect(f)
		}
	}
	if rescan {
		scan()
	}
}

func (m *mounted) root() *region {
	for m.parent != nil {
		m = m.parent
	}
	return m.region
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
		return m.region.end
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
	p := m.parent
	for ; p.parent != nil; p = p.parent {
		if !p.el.IsNull() {
			return p.el
		}
	}
	return p.region.parent()
}

// place is where the next DOM node goes: in parent, before next.
type place struct {
	parent, next js.Value
	end          js.Value // what follows the nodes to use or replace, or null
	hydrate      bool     // use the nodes that are already there
}

func (p *place) put(el js.Value) {
	if el.Equal(p.next) {
		p.next = el.Get("nextSibling")
	} else {
		p.parent.Call("insertBefore", el, p.next)
	}
}

func (p *place) putRange(first, last js.Value) {
	if first.Equal(p.next) {
		p.next = last.Get("nextSibling")
	} else {
		moveRange(first, last, p.parent, p.next)
	}
}

// add puts a new node on the page.
func (p *place) add(parent *mounted, n Node) *mounted {
	m := &mounted{node: n, parent: parent, el: js.Null(), last: js.Null()}
	switch {
	case n.component != nil:
		m.in = &instance{at: m, setup: newest(js.ValueOf(n.component.setup)), children: Node{kids: n.kids}}
		if !protect(func() { n.component.start(m.in) }) {
			m.in.render, m.in.mounted = nil, nil // it stays empty
		}
		p.render(m)
		meta.Push(&added, m.in)
	case n.frame != nil:
		p.addFrame(m, n.frame)
	case n.slot != nil:
		p.putSlot(m)
	case n.tag == "":
		p.kids(m, n.kids)
	case n.tag == textTag:
		m.el = p.text(n.text)
		p.put(m.el)
	case n.tag == htmlTag:
		p.addHTML(m)
	default:
		el := p.next
		reuse := p.hydrate && !el.Equal(p.end) && el.Get("localName").Equal(js.ValueOf(n.tag))
		if !reuse {
			el = p.create(n.tag)
			m.setAttrs(el, nil, n.attrs)
		} else if n.tag == "input" || n.tag == "textarea" || n.tag == "select" {
			noteEdit(el)
		}
		m.el = el
		m.listen(n.events)
		inside := &place{parent: el, next: el.Get("firstChild"), end: js.Null(), hydrate: reuse && n.tag != "textarea"}
		if n.hasKids() {
			inside.kids(m, n.kids)
			inside.clear()
		}
		if n.tag == "select" && !reuse {
			m.setAttrs(el, nil, n.attrs) // the options did not exist before
		}
		p.put(el)
		if n.ref != nil {
			protect(func() { n.ref(meta.As[dom.Element](el)) })
		}
	}
	return m
}

// hasKids reports whether the nodes in an element are rendered. Text can be the value of
// a textarea instead. What is in <noscript> would become real elements, whose frames load
// and whose inputs are sent.
func (n Node) hasKids() bool {
	return n.tag != "noscript" && (n.tag != "textarea" || len(n.kids) > 0)
}

// addHTML puts UnsafeHTML on the page.
func (p *place) addHTML(m *mounted) {
	if p.hydrate && !p.next.Equal(p.end) && marked(p.next, "h") {
		m.el, m.last = p.next, endOf(p.next)
		p.next = m.last.Get("nextSibling")
		return
	}
	m.el, m.last = newComment("[h"), newComment("]")
	p.put(m.el)
	p.put(m.last)
	p.fillHTML(m)
}

// fillHTML changes the DOM nodes of UnsafeHTML to its current text.
func (p *place) fillHTML(m *mounted) {
	text := m.node.text
	if hasMarks(text) {
		logError(errMarks)
		text = ""
	}
	// What HTML means depends on the element that it is in, such as for <tr>. An island
	// can also be in a fragment, or in an element with its own code.
	from := document().Call("createElement", "template")
	if name := p.parent.Get("localName"); exists(name) && !strings.Contains(name.String(), "-") {
		from = document().Call("createElementNS", p.parent.Get("namespaceURI"), name)
	}
	from.Set("innerHTML", text)
	if content := from.Get("content"); exists(content) {
		from = content
	}
	disableNoscript(from)
	morph(p.parent, m.el.Get("nextSibling"), m.last, from.Get("firstChild"), js.Null())
}

func (p *place) create(tag string) js.Value {
	ns := p.parent.Get("namespaceURI")
	if tag == "svg" {
		ns = js.ValueOf("http://www.w3.org/2000/svg")
	} else if !exists(ns) || p.parent.Get("localName").String() == "foreignObject" {
		return document().Call("createElement", tag)
	}
	return document().Call("createElementNS", ns, tag)
}

// text returns a text node. Text that is next to other text in a component is a
// single node in HTML, so it is split.
func (p *place) text(s string) js.Value {
	if p.hydrate && s != "" && !p.next.Equal(p.end) && p.next.Get("nodeType").Int() == 3 {
		data := js.ValueOf(s)
		if p.next.Get("data").Call("startsWith", s).Bool() {
			if p.next.Get("length").Int() > data.Length() {
				p.next.Call("splitText", data.Length())
			}
			return p.next
		}
	}
	return document().Call("createTextNode", s)
}

// clear removes the DOM nodes that are left.
func (p *place) clear() {
	for !p.next.Equal(p.end) {
		el := p.next
		p.next = el.Get("nextSibling")
		el.Call("remove")
	}
}

// render renders the component at m. If that fails, it stays as it was.
func (p *place) render(m *mounted) {
	m.in.dirty = false
	n := Node{}
	if len(m.kids) > 0 {
		n = m.kids[0].node
	}
	if m.in.render != nil {
		protect(func() { n = m.in.render() })
	}
	p.kids(m, []Node{n})
}

// change turns m into n, which is the same kind of node.
func (p *place) change(m *mounted, n Node) {
	old := m.node
	m.node = n
	switch {
	case n.component != nil:
		n.component.update(m.in)
		m.in.children = Node{kids: n.kids}
		p.render(m)
	case n.frame != nil:
		m.frame.name = n.frame.name
		if n.frame.src != old.frame.src {
			m.frame.loadSoon(n.frame.src)
		}
		p.putRange(m.el, m.last)
	case n.slot != nil:
		p.putRange(m.el, m.last)
	case n.tag == "":
		p.kids(m, n.kids)
	case n.tag == textTag:
		if n.text != old.text {
			m.el.Set("data", n.text)
		}
		p.put(m.el)
	case n.tag == htmlTag:
		p.putRange(m.el, m.last)
		if n.text != old.text {
			p.fillHTML(m)
		}
	default:
		m.listen(n.events)
		if n.hasKids() {
			inside := &place{parent: m.el, next: m.el.Get("firstChild"), end: js.Null()}
			inside.kids(m, n.kids)
		}
		m.setAttrs(m.el, old.attrs, n.attrs)
		p.put(m.el)
	}
}

func same(a, b Node) bool {
	if a.tag != b.tag || a.key != b.key || a.slot != b.slot || (a.component == nil) != (b.component == nil) {
		return false
	}
	return a.component == nil || newest(js.ValueOf(a.component.setup)).Equal(newest(js.ValueOf(b.component.setup)))
}

// kids changes what is inside m to nodes. Nodes with a key are matched to the old
// ones by key, and others by their order.
func (p *place) kids(m *mounted, nodes []Node) {
	olds := make([]*mounted, len(nodes))
	if len(m.kids) > 0 {
		keyed := map[string]*mounted{}
		var rest []*mounted
		for _, kid := range m.kids {
			if kid.node.key != "" {
				keyed[kid.node.key] = kid
			} else {
				rest = append(rest, kid)
			}
		}
		used := map[*mounted]bool{}
		at := 0
		for i, n := range nodes {
			var old *mounted
			if n.key != "" {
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
	}
	var kids []*mounted
	for i, n := range nodes {
		kid := olds[i]
		if kid != nil {
			p.change(kid, n)
		} else {
			kid = p.add(m, n)
		}
		meta.Push(&kids, kid)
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
	last := m.el
	if !m.last.IsNull() {
		last = m.last
	}
	if m.el.Equal(p.next) {
		p.next = last.Get("nextSibling")
	}
	m.keepSlots()
	if m.node.slot != nil {
		return // keepSlots moved it
	}
	moveRange(m.el, last, newFragment(), js.Null())
}

// keepSlots moves the slot in m, if there is one, to where it stays while it is
// not on the page.
func (m *mounted) keepSlots() {
	if m.node.slot != nil {
		m.node.slot.hold()
		return
	}
	for _, kid := range m.kids {
		kid.keepSlots()
	}
}

// stop ends the components, handlers, and frames in m.
func (m *mounted) stop() {
	for _, kid := range m.kids {
		kid.stop()
	}
	for _, l := range m.listeners {
		l.stop()
	}
	if m.frame != nil {
		m.frame.stop()
	}
	if m.in != nil {
		m.in.removed = true
		for _, f := range m.in.cleanup {
			protect(f)
		}
	}
}

var errScript = errors.New("blocked a URL that runs a script")

func (m *mounted) setAttrs(el js.Value, old, attrs []attr) {
	was := map[string]string{}
	for _, a := range old {
		was[a.name] = a.value
	}
	for _, a := range attrs {
		v, ok := was[a.name]
		if !a.safe(m.node.tag) {
			if !ok || v != a.value {
				logError(errScript)
			}
			continue // and remove the old one
		}
		delete(was, a.name)
		switch a.name {
		case "value":
			// The attribute has no effect after someone types. Compare with the
			// element, because that may have changed.
			if el.Get("value").String() != a.value && !(refreshing && ok && v == a.value) {
				el.Set("value", a.value)
			}
		case "checked":
			if !(refreshing && ok) {
				el.Set("checked", true)
			}
		}
		if !ok || v != a.value {
			el.Call("setAttribute", a.name, a.value)
		}
	}
	for name := range was {
		if name == "checked" {
			el.Set("checked", false)
		}
		el.Call("removeAttribute", name)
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
			listen(m.el, e.name, func(e js.Value) {
				if l.f != nil {
					l.stop()
					ctx, cancel := context.WithCancel(context.Background())
					l.cancel = cancel
					f := l.f
					reportFailure(js.ValueOf(meta.Async(func() struct{} {
						f(ctx, meta.As[dom.Event](e))
						return struct{}{}
					})))
				}
			})
		}
		l.f = e.f
	}
}
