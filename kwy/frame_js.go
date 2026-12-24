//go:build js

package kwy

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// FrameHandle is a frame on the page. Its content is either HTML, or nodes from a
// route that ran in the browser.
type FrameHandle struct {
	region
	name, src string
	top       bool
	state, id string   // from the mark
	content   *mounted // nil if the content is HTML

	latest  int // counts loads, so that only the last one has an effect
	cancel  context.CancelFunc
	unwatch func()
	loaded  bool // it has content, and not a fallback or an error
	sent    bool // the content is the response to a form
	refresh bool // it is loading because of Refresh
	status  int  // of the content, or 0
	stopped bool
}

var (
	page   *FrameHandle
	frames []*FrameHandle
	rescan bool // there may be new marks on the page

	errReplaced = errors.New("another load of the frame started")
)

// Page returns the frame that has the whole page.
func Page() *FrameHandle { return page }

// FrameNamed returns the frame with a name on the page, or nil.
func FrameNamed(name string) *FrameHandle {
	for _, f := range frames {
		if f.name == name && f.start.Get("isConnected").Bool() {
			return f
		}
	}
	return nil
}

// Source returns the URL that the frame shows.
func (f *FrameHandle) Source() string { return f.src }

// Status returns the HTTP status of the content that the frame shows, or 0 if it has
// none yet.
func (f *FrameHandle) Status() int { return f.status }

// Reload loads the frame's content again. Islands and components keep their state.
func (f *FrameHandle) Reload() error { return f.Load(f.src) }

// Load shows the content of another URL in the frame. The address bar does not
// change.
func (f *FrameHandle) Load(src string) error {
	_, err := f.load(&load{method: http.MethodGet, src: src})
	return err
}

// loadSoon loads content without waiting for it.
func (f *FrameHandle) loadSoon(src string) {
	go func() {
		err := f.Load(src)
		if err == nil || errors.Is(err, errReplaced) {
			return
		}
		if showFailed != nil && !f.loaded {
			showFailed(f, src, err) // it also reports the error
			return
		}
		logError(err)
		if !f.loaded {
			f.retryOnline(src)
		}
	}()
}

// showFailed is set by Run. Otherwise, there is no app that could say what to show.
var showFailed func(f *FrameHandle, src string, err error)

// retryOnline loads a frame without content again once there is a connection.
func (f *FrameHandle) retryOnline(src string) {
	this := f.latest
	js.Global().Call("addEventListener", "online", js.FuncOf(func(js.Value, []js.Value) any {
		if !f.stopped && f.latest == this {
			f.loadSoon(src)
		}
		return nil
	}), meta.Object(map[string]bool{"once": true}))
}

// load is a request for the content of a frame.
type load struct {
	method, src string
	body        js.Value // FormData or undefined
	multipart   bool
	visit       bool // the user followed a link or sent a form
	push        bool // and the address did not change yet
	// next is set if the request was handled, and redirected to this URL. If a route in the
	// browser did that, only a server has the URL.
	next string
	// hash is the fragment of the URL that a redirect went to.
	hash      string
	redirects int // that led to this load, without those that fetch follows
}

// redirected returns the load for a URL that l was redirected to.
func (l *load) redirected(url string) *load {
	l.next = url
	src, hash := cutHash(url, l.hash)
	return &load{method: http.MethodGet, src: src, visit: l.visit, push: l.push, hash: hash, redirects: l.redirects + 1}
}

// cutHash separates a URL into what is before its fragment, and the fragment with its #.
// Without one, the fragment is old, as in a browser.
func cutHash(url, old string) (src, hash string) {
	src, hash, ok := strings.Cut(url, "#")
	if !ok {
		return src, old
	}
	return src, "#" + hash
}

// result is the content for a frame, as either a node or HTML.
type result struct {
	src         string // after redirects
	hash        string // the fragment of a redirect
	status      int
	title       string
	head        []Node   // see Context.Head
	headMark    js.Value // the same in HTML, or null
	node        Node
	html        bool
	whole       bool       // it is for the page, and not for the frame that requested it
	leave       string     // the page must go to this URL instead
	sent        bool       // it is the response to a form
	first, last js.Value   // the HTML is between these, or up to the end if last is null
	styles      []js.Value // see loadStyles
}

// router responds to a request in the browser. It returns nil if a server must do
// it, and sets l.next if that is a request for another URL.
//
//js:async
type router func(ctx context.Context, f *FrameHandle, l *load) *result

// inPage is set by Run.
var inPage router

func (f *FrameHandle) load(l *load) (*result, error) {
	f.latest++
	this := f.latest
	if f.cancel != nil {
		f.cancel()
	}
	if f.unwatch != nil {
		f.unwatch()
		f.unwatch = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	var res *result
	var err error
	if inPage != nil {
		res = inPage(ctx, f, l)
	}
	if res == nil && f.latest == this {
		if l.next != "" {
			l = l.redirected(l.next)
		}
		res, err = fetch(ctx, f, l)
	}
	if res != nil {
		awaitStyles(res.styles)
	}
	await(codeStyles)
	if f.latest != this || f.stopped {
		return nil, errReplaced
	}
	f.cancel = nil
	cancel()
	if err != nil {
		return nil, err
	}
	if res.leave != "" {
		return res, leave(res.leave, l)
	}
	if unchanged(res.status) {
		return res, nil
	}
	if res.whole && !f.top {
		page.interrupt()
		page.show(res)
		if !l.visit || l.push {
			showAddress(res.src+res.hash, l.push)
		}
		if !scrollToHash(res.hash) {
			js.Global().Call("scrollTo", 0, 0)
		}
		return res, nil
	}
	if res.status >= 500 && !f.top && f.loaded {
		// What is there is better than an error.
		return nil, errors.New("" + res.src + " failed with status " + strconv.Itoa(res.status))
	}
	f.show(res)
	if l.visit && !f.top {
		scrollToHash(res.hash)
	}
	return res, nil
}

// scrollToHash scrolls to the element that a fragment is for, if there is one.
func scrollToHash(hash string) bool {
	if hash == "" {
		return false
	}
	el := document().Call("getElementById", unescape(hash[1:]))
	if el.IsNull() {
		return false
	}
	el.Call("scrollIntoView")
	return true
}

// interrupt makes what the frame is loading have no effect.
func (f *FrameHandle) interrupt() {
	f.latest++
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
}

func (f *FrameHandle) show(res *result) {
	f.src = res.src
	f.status = res.status
	f.loaded = res.status < 500
	f.sent = res.sent
	if f.top {
		if res.title != "" {
			document().Set("title", res.title)
		}
		res.showHead()
	}
	if res.html {
		if res.status >= 500 && !f.top {
			f.logStatus()
		}
		f.showHTML(res.first, res.last)
	} else {
		f.showNode(res.node)
	}
}

// pageHead has the nodes of Context.Head if a route in the browser made them.
var pageHead *mounted

// headMark returns the start of what the head of a document has only for its page, or null.
func headMark(doc js.Value) js.Value {
	n := doc.Get("head").Get("firstChild")
	for !n.IsNull() && !marked(n, "p") {
		n = n.Get("nextSibling")
	}
	return n
}

// showHead replaces what the head has for the page that was there before.
func (res *result) showHead() {
	start := headMark(document())
	if start.IsNull() {
		if len(res.head) == 0 && !exists(res.headMark) {
			return
		}
		start = newComment("[p")
		document().Get("head").Call("append", start, newComment("]"))
	}
	end := endOf(start)
	if !res.html {
		if pageHead == nil {
			removeBetween(start, end)
			pageHead = &mounted{region: &region{start: start, end: end, frame: page}, el: js.Null(), last: js.Null()}
		}
		pageHead.region.place(false).kids(pageHead, res.head)
		return
	}
	if pageHead != nil {
		pageHead.stop()
		pageHead = nil
		removeBetween(start, end)
	}
	first, last := js.Null(), js.Null()
	if exists(res.headMark) {
		first, last = res.headMark.Get("nextSibling"), endOf(res.headMark)
	}
	morph(document().Get("head"), start.Get("nextSibling"), end, first, last)
}

func (f *FrameHandle) showNode(n Node) {
	if f.content == nil {
		removeBetween(f.start, f.end)
		f.content = &mounted{region: &f.region, el: js.Null(), last: js.Null()}
	}
	refreshing, f.refresh = f.refresh, false
	f.place(false).kids(f.content, []Node{n})
	refreshing = false
	sweep()
	start()
}

// showHTML shows the nodes from first up to last.
func (f *FrameHandle) showHTML(first, last js.Value) {
	if f.content != nil {
		f.content.stop()
		f.content = nil
		removeBetween(f.start, f.end)
	}
	morph(f.parent(), f.start.Get("nextSibling"), f.end, first, last)
	scan()
}

// receive takes the source and content from new HTML for the same frame.
func (f *FrameHandle) receive(mark, end js.Value) {
	src, loaded, status := f.src, f.loaded, f.status
	f.start.Set("data", mark.Get("data"))
	f.read()
	switch f.state {
	case "ok":
		f.interrupt() // what is loading now is older
		if unchanged(f.status) || f.status >= 500 && loaded && f.src == src {
			f.loaded, f.status = loaded, status // what is there is better
			return
		}
		f.showHTML(mark.Get("nextSibling"), end)
	case "load":
		f.loadSoon(f.src) // the old content is better than a fallback
	case "lazy":
		if f.src != src {
			f.loadSoon(f.src)
		}
	}
}

func (f *FrameHandle) read() {
	parts := fields(f.start, 3)
	f.state, f.id, f.name, f.src = parts[0], parts[1], parts[2], unescape(parts[3])
	if status, err := strconv.Atoi(f.state); err == nil {
		f.state = "ok"
		f.arrived(status)
	} else if f.state == "ok" {
		f.arrived(http.StatusOK)
	}
	if f.src == "" {
		location := js.Global().Get("location")
		f.src = location.Get("pathname").String() + location.Get("search").String()
	}
}

// arrived notes the status of content that was in the HTML of a page.
func (f *FrameHandle) arrived(status int) {
	f.status = status
	f.loaded = status < 500 && !unchanged(status)
	if status >= 500 {
		f.logStatus()
	}
}

func (f *FrameHandle) logStatus() {
	logError(errors.New("the frame " + f.src + " failed with status " + strconv.Itoa(f.status)))
}

func (f *FrameHandle) stop() {
	f.stopped = true
	if f.cancel != nil {
		f.cancel()
	}
	if f.unwatch != nil {
		f.unwatch()
	}
	if f.content != nil {
		f.content.stop()
	}
}

func newFrame(start, end js.Value) *FrameHandle {
	f := &FrameHandle{}
	f.region = region{start: start, end: end, frame: f}
	start.Set("$part", js.ValueOf(f))
	meta.Push(&frames, f)
	return f
}

// begin starts loading the content if it is not there.
func (f *FrameHandle) begin() {
	switch f.state {
	case "load":
		f.loadSoon(f.src)
	case "lazy":
		f.unwatch = whenVisible(f.start, f.end, func() { f.loadSoon(f.src) })
	case "wait":
		if !receiving && f.template().IsNull() {
			f.loadSoon(f.src) // the server stopped before sending it
		}
	}
}

// template returns the element with the content of a frame that the server sends after
// the page, or null if it is not there.
func (f *FrameHandle) template() js.Value {
	return document().Call("querySelector", `template[data-frame="`+f.id+`"]`)
}

// addFrame puts a frame of a component on the page.
func (p *place) addFrame(m *mounted, spec *frameSpec) {
	if p.hydrate && !p.next.Equal(p.end) && marked(p.next, "f") {
		start := p.next
		existing := start.Get("$part")
		if existing.IsUndefined() {
			m.frame = newFrame(start, endOf(start))
			m.frame.read()
			m.frame.begin()
		} else {
			m.frame = asPointer[FrameHandle](existing)
		}
		m.el, m.last = start, m.frame.end
		p.next = m.last.Get("nextSibling")
		return
	}
	m.el, m.last = newComment("[f"), newComment("]")
	p.put(m.el)
	p.put(m.last)
	f := newFrame(m.el, m.last)
	m.frame = f
	f.name, f.src, f.state = spec.name, spec.src, "load"
	if spec.load == Lazy {
		f.state = "lazy"
	}
	f.content = &mounted{region: &f.region, el: js.Null(), last: js.Null()}
	if spec.fallback != nil {
		f.place(false).kids(f.content, []Node{*spec.fallback})
	}
	meta.Push(&newFrames, f)
	rescan = true
}

var newFrames []*FrameHandle // created by components, and not started

// scan finds new frames and islands on the page.
func scan() {
	rescan = false
	sweep()
	var found []*IslandRoot
	walker := document().Call("createTreeWalker", document(), 128) // comments
	for n := walker.Call("nextNode"); !n.IsNull(); n = walker.Call("nextNode") {
		if !n.Get("$part").IsUndefined() {
			continue
		}
		if marked(n, "f") {
			f := newFrame(n, endOf(n))
			f.read()
			if page == nil {
				page = f
				f.top = true
				whole = f.state == "load"
			}
			meta.Push(&newFrames, f)
		} else if marked(n, "i") {
			is := newIslandRoot(n)
			is.frame = enclosing(n)
			meta.Push(&islands, is)
			meta.Push(&found, is)
		}
	}
	list := newFrames
	newFrames = nil
	for _, f := range list {
		if !f.stopped {
			f.begin()
		}
	}
	for _, is := range found {
		if is.changed() {
			reloadPage()
			return
		}
		is.begin()
	}
}

// enclosing returns the innermost frame that n is in.
func enclosing(n js.Value) *FrameHandle {
	for {
		for prev := n.Get("previousSibling"); !prev.IsNull(); prev = prev.Get("previousSibling") {
			if marked(prev, "f") && endOf(prev).Call("compareDocumentPosition", n).Int()&2 != 0 {
				return asPointer[FrameHandle](prev.Get("$part"))
			}
		}
		n = n.Get("parentNode")
		if n.IsNull() {
			return page
		}
	}
}

// sweep stops the frames and islands that are not on the page any more.
func sweep() {
	// Islands are in the order that they were found, so the owner of a slot comes
	// before the islands in it.
	var alive []*IslandRoot
	for _, is := range islands {
		if is.alive() {
			alive = append(alive, is)
		} else {
			is.stop()
		}
	}
	islands = alive
	var shown []*FrameHandle
	for _, f := range frames {
		if attached(f.start) {
			shown = append(shown, f)
		} else if !f.stopped {
			f.stop()
		}
	}
	frames = shown
}

// fetch gets content from a server, or from a static file.
func fetch(ctx context.Context, f *FrameHandle, l *load) (*result, error) {
	kind := "frame"
	if f.top {
		kind = "page"
	}
	abort := js.Global().Get("AbortController").New()
	context.AfterFunc(ctx, func() { abort.Call("abort") })
	options := map[string]any{
		"method":  l.method,
		"headers": meta.Object(map[string]string{requestHeader: kind}),
		"signal":  abort.Get("signal"),
	}
	if l.method != http.MethodGet {
		options["body"] = l.body
		if !l.multipart {
			options["body"] = js.Global().Get("URLSearchParams").New(l.body)
		}
	}
	res, err := meta.Await(meta.As[meta.Promise[js.Value]](js.Global().Call("fetch", l.src, meta.Object(options))))
	if err != nil {
		return nil, err
	}
	url := js.Global().Get("URL").New(res.Get("url"))
	src := url.Get("pathname").String() + url.Get("search").String()
	header := func(name string) js.Value { return res.Get("headers").Call("get", name) }
	if to := header("X-App-Redirect"); exists(to) {
		if l.redirects >= 10 {
			return nil, errRedirects
		}
		url := resolve(to.String(), res.Get("url").String())
		return fetch(ctx, f, l.redirected(pathOf(url)+url.Get("hash").String()))
	}
	out := &result{src: src, hash: l.hash, status: res.Get("status").Int(), html: true, whole: exists(header("X-App-Page")), sent: l.method != http.MethodGet && !res.Get("redirected").Bool()}
	if to := header("X-App-Location"); exists(to) {
		out.leave = resolve(to.String(), res.Get("url").String()).Get("href").String()
		return out, nil
	}
	if unchanged(out.status) {
		return out, nil
	}
	top := f.top || out.whole
	kindOf := header("Content-Type")
	if kindOf.IsNull() || !strings.HasPrefix(kindOf.String(), "text/html") {
		if f.top && l.method == http.MethodGet {
			loadPage(src + l.hash)
			return nil, errReplaced
		}
		return nil, errors.New("" + src + " is not HTML")
	}
	text, err := meta.Await(meta.As[meta.Promise[string]](res.Call("text")))
	if err != nil {
		return nil, err
	}
	version := header("X-App-Version")
	var styles []string
	if list := header("X-App-Styles"); exists(list) {
		styles = strings.Fields(list.String())
	}
	if !strings.HasPrefix(strings.ToLower(text[:min(len(text), 100)]), "<!doctype") {
		template := document().Call("createElement", "template")
		template.Set("innerHTML", text)
		disableNoscript(template.Get("content"))
		out.first, out.last = template.Get("content").Get("firstChild"), js.Null()
	} else {
		doc := js.Global().Get("DOMParser").New().Call("parseFromString", text, "text/html")
		disableNoscript(doc)
		out.title = doc.Get("title").String()
		out.headMark = headMark(doc)
		if gotPage != nil && top {
			gotPage(doc)
		}
		script := appScript(doc)
		mark := js.Null()
		if !script.IsNull() {
			version = script.Call("getAttribute", "src")
			if top {
				mark = findMark(doc, "f")
			} else {
				mark = findMark(doc, "c")
			}
		}
		if mark.IsNull() {
			if top && l.method == http.MethodGet {
				loadPage(src + l.hash) // it is not a page of this app
				return nil, errReplaced
			}
			return nil, errors.New("" + src + " has no content for a frame")
		}
		out.first, out.last = mark.Get("nextSibling"), endOf(mark)
		styles = receiveStyles(doc)
	}
	if exists(version) && version.String() != ownVersion() && l.method == http.MethodGet && ctx.Err() == nil {
		// The app was updated, and new code cannot work with this page's.
		if top {
			loadPage(src + l.hash)
		} else {
			reloadPage()
		}
		return nil, errReplaced
	}
	out.styles = loadStyles(styles)
	return out, nil
}

func resolve(url, base string) js.Value { return js.Global().Get("URL").New(url, base) }

func external(url string) bool {
	location := js.Global().Get("location")
	return !resolve(url, location.Get("href").String()).Get("origin").Equal(location.Get("origin"))
}

// leave makes the page go to an absolute URL, because of a response to l.
func leave(url string, l *load) error {
	if isScript(url) {
		return errScript
	}
	if external(url) {
		// This keeps no history entry for an address that was never shown.
		how := "replace"
		if l.push {
			how = "assign"
		}
		js.Global().Get("location").Call(how, url)
		return nil
	}
	if pathOf(resolve(url, url)) == pathOf(js.Global().Get("location")) {
		if !l.visit {
			return errors.New("the frame " + l.src + " goes to the page that it is in") // it would never end
		}
		if strings.Contains(url, "#") {
			go reloadAt(url, !l.push)
			return nil
		}
	}
	navigate(url, !l.push)
	return nil
}

// reloadAt loads the content of the page again, and then goes to a URL that only differs
// from the page's by its fragment. A browser would only scroll there.
func reloadAt(url string, replace bool) {
	defer showPending(document().Get("documentElement"))()
	err := page.Load(pathOf(resolve(url, url)))
	if errors.Is(err, errReplaced) {
		return
	}
	if err != nil {
		logError(err)
		loadPage(url) // the browser explains the problem
		return
	}
	navigate(url, replace)
}

func ownVersion() string {
	return appScript(document()).Call("getAttribute", "src").String()
}

func findMark(doc js.Value, kind string) js.Value {
	walker := doc.Call("createTreeWalker", doc, 128)
	for n := walker.Call("nextNode"); !n.IsNull(); n = walker.Call("nextNode") {
		if marked(n, kind) {
			return n
		}
	}
	return js.Null()
}
