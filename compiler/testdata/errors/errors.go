// Package errors holds valid Go that esgo cannot compile, or refuses to.
package errors

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

type Plain struct{ X int }

//js:typed
type Value struct{ X int }

func (v Value) Get() int { return v.X }

//js:typed
type Ptr struct{ X int }

func (p *Ptr) Get() int { return p.X }

type Getter interface{ Get() int }

type ID int

func (id *ID) Get() int { return int(*id) }

func bits(a uint64) uint64 {
	return ^a // want "the bitwise operator ^ on uint64, whose result does not fit in a JavaScript number, is not supported yet"
}

func waitsInLoop(seq func(func(int) bool), c chan int) {
	for v := range seq {
		c <- v // want "waiting inside a loop over an iterator function is not supported yet"
	}
}

func chars(s string) {
	strings.Title(s) // want "strings.Title is not supported by esgo"
}

func forms(p *Ptr, v Value) {
	var g Getter = p
	g = v
	g = &v              // want "*Value cannot be stored in an interface, because type checks use Value"
	_, _ = any(g).(Ptr) // want "type checks for Ptr must use *Ptr"
}

func boxedID(id ID) Getter {
	return &id // want "storing a pointer to ID, which is not a struct, in an interface is not supported yet"
}

func slow() { time.Sleep(1) }

func call(f func()) { f() }

func asyncValue() {
	call(slow)              // want "async function used where a sync function is expected; use a named function type with //js:async"
	call(func() { slow() }) // want "async function used where a sync function is expected; use a named function type with //js:async"
}

func useLater(p Plain) int {
	time.Sleep(1)
	return p.X
}

func asyncStruct() {
	p := Plain{1}
	useLater(Plain{2})
	useLater(p) // want "passing a struct that could change to an async function is not supported yet"
	p.X = 5
}

func keep[T any](list []T, v T) []T { return append(list, v) }

func keepTwice[T any](v T) []T { return []T{v, v} }

func pointer[T any](v T) *T { return &v }

type node[T any] struct {
	next *node[T]
	item *T
}

func newNode[T any](v T) *node[T] { return &node[T]{item: &v} }

func (n *node[T]) each(f func(*T)) { f(n.item) }

func swap[T any](a, b *T) { *a, *b = *b, *a }

func pointers[T any](list []T) (out []*T) {
	for _, v := range list {
		out = append(out, &v)
	}
	return out
}

func boxedAny[T any](p *T) any { return p }

type pointerTo[T any] struct{ v T }

func (p *pointerTo[T]) Ptr() *T { return &p.v }

type hasPtr interface{ Ptr() *int }

func same[T comparable](a, b T) bool { return a == b }

func returnTwice[T any]() (T, T) {
	var v T
	return v, v
}

func keepAndReturn[T any](list []T) ([]T, T) {
	var v T
	list = append(list, v)
	return list, v
}

func returnCaptured[T any](n int) (T, func() T) {
	var v T
	f := func() T { return v }
	if n == 0 {
		return v, f
	}
	return v, f
}

func generics(p Plain) {
	returnTwice[int]()
	returnTwice[Plain]()      // want "returnTwice keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	keepAndReturn[Plain](nil) // want "keepAndReturn keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	returnCaptured[Plain](1)  // want "returnCaptured keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	keep([]Plain{}, p)
	keepTwice(1)
	keepTwice(p) // want "keepTwice keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	pointer(1)
	pointer(p)
	n := newNode(p)
	n.each(nil)
	println(n.item.X)
	swap(&p.X, &p.X)
	swap(&p, &p)                       // want "swap keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	pointers([]Plain{p})               // want "pointers keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	boxedAny(&p)                       // want "boxedAny converts values of type Plain to an interface, which is not supported yet"
	println(hasPtr(&pointerTo[int]{})) // want "storing pointerTo[int] in an interface is not supported yet, because its method Ptr depends on a type argument"
	newNode(1).each(func(n *int) { *n++ })
	same(p, p) // want "same compares values of type Plain, which is not supported yet"
	keep([]*Plain{}, &p)
}

func writes(s []int) { s[0] = 1 }

func writesToo(s []int) { writes(s) }

func subslices(s []int, f func([]int)) {
	writesToo(s[1:])      // want "writesToo writes to subslice; use slices.Clone"
	f(s[1:])              // want "cannot tell whether this call writes to subslice; use slices.Clone"
	copy(s[1:], []int{1}) // want "copy writes to subslice; use slices.Clone"
	s[1:][0] = 1          // want "write through subslice; use slices.Clone"
	for part := range slices.Chunk(s, 2) {
		part[0] = 1     // want "write through subslice part; use slices.Clone"
		writesToo(part) // want "writesToo writes to subslice part; use slices.Clone"
	}
	writesToo(slices.Replace(s[1:], 0, 1, 2)) // want "slices.Replace writes to subslice; use slices.Clone"
}

//js:inline
func big() { // want "//js:inline functions must have one simple statement"
	println(1)
	println(2)
}

//js:ref // want "//js:ref has no effect here"
var misplaced int

//js:typed // want "//js:typed has no effect here"
func typedFunc() {}

//js:polyfill // want "//js:polyfill has no effect here"
func polyfillWithBody() {}

//js:polyfill
func noSuchPolyfill() // want "esgo has no polyfill named noSuchPolyfill"

//js:sync // want "//js:sync has no effect here"
type syncType struct{}

//js:ref // want "//js:ref has no effect here"
type refInt int

//js:async // want "//js:async has no effect here"
type asyncStructType struct{}

//js:readonly // want "//js:readonly has no effect here"
type readonlyStruct struct{}

//js:typed // want "//js:typed has no effect here"
type typedAlias = Plain

//js:typed // want "//js:typed has no effect here"
type misplacedMethods interface {
	//js:sync // want "//js:sync has no effect here"
	M()
}

//js:doesntexist // want "unknown directive //js:doesntexist"
func unknownDirective() {
	//js:snyc // want "unknown directive //js:snyc"
	println(1)
}

func printing() { fmt.Println("x") } // want "fmt.Println is not supported by esgo"

func fillAll(s ...int) { s[0] = 1 }

func variadic(s []int) {
	fillAll(1, 2)
	fillAll(s...) // want "fillAll writes to its variadic parameter, which would not change this slice; use slices.Clone"
}

type counter struct{ n int }

var total counter

//js:readonly
func (c *counter) Peek() int { c.n++; return c.n } // want "//js:readonly function counter.Peek writes to its receiver"

func (c *counter) add() { c.n++ }

//js:readonly
func (c *counter) Next() int {
	c.add() // want "//js:readonly function counter.Next writes to its receiver"
	return c.n
}

//js:readonly
func bump(c *counter) {
	c.n++ // want "//js:readonly function bump writes to a parameter"
}

//js:readonly
func bumpTotal() {
	total.add() // want "//js:readonly function bumpTotal writes to a variable declared outside it"
}

//js:readonly
func waits() { // want "//js:readonly function waits waits, so other code can run"
	slow()
}

// These only write to what they create.
//
//js:readonly
func fresh(c counter) *counter {
	c.n++
	d := &counter{}
	d.n = c.n
	d.add()
	return d
}

type viewer interface {
	//js:readonly
	View() int
}

type goodView struct{ c *counter }

func (g goodView) View() int { return g.c.n }

type badView struct{ c *counter }

func (b *badView) View() int { b.c.add(); return b.c.n }

func view[V viewer](v V) int { return v.View() }

func views(c *counter) {
	var v viewer = goodView{c}
	v = &badView{c} // want "*badView cannot be used as viewer, because its method View must be readonly, but writes to its receiver"
	println(v.View())
	println(view(&badView{c})) // want "*badView cannot be used as viewer, because its method View must be readonly, but writes to its receiver"
}

//js:readonly
type reader func(c *counter) int

func read(f reader) int { return f(&total) }

func readers() {
	read(func(c *counter) int { return c.n })
	read(func(c *counter) int { c.n++; return c.n })     // want "reader must be readonly, but this function writes to a parameter"
	read(func(c *counter) int { total.n++; return c.n }) // want "reader must be readonly, but this function writes to a variable declared outside it"
}

//js:readonly // want "//js:readonly has no effect here"
var alsoMisplaced int

type usesNoJSON struct{ List []*anyJSON }

type anyJSON struct{ V any }

type treeJSON []treeJSON

type rawJSON struct{ N int }

func (rawJSON) MarshalJSONTo() error      { return nil }
func (*rawJSON) UnmarshalJSONFrom() error { return nil }

type waitText int

func (waitText) MarshalText() ([]byte, error) {
	time.Sleep(1)
	return nil, nil
}

func (*waitText) UnmarshalText(b []byte) error {
	time.Sleep(1)
	return nil
}

type waitJSON int

func (waitJSON) MarshalJSON() ([]byte, error) {
	time.Sleep(1)
	return json.Marshal(1)
}

type textName string

type textValue struct{ N int }

func (textValue) MarshalText() ([]byte, error) { return nil, nil }

type noFields struct{ n int }

func jsonEmbedded() {
	_, _ = json.Marshal(struct{ textName }{}) // want "using JSON with the embedded field textName, which is not a struct and has no JSON name, is not supported yet"
	_, _ = json.Marshal(struct {              // want "using JSON with the embedded field F, whose type has its own JSON methods, is not supported yet"
		F textValue `json:",embed"`
	}{})
	_, _ = json.Marshal(struct { // want "an option in the JSON tag of an embedded struct is not supported yet"
		noFields `json:",omitempty"`
		N        int
	}{})
	_, _ = json.Marshal(struct { // want "using JSON with a struct that has no exported fields is not supported yet"
		noFields
		N int
	}{})
	_, _ = json.Marshal(struct { // want "using JSON with the embedded field M, which is not a struct and has no JSON name, is not supported yet"
		M map[string]int `json:",embed"`
	}{})
	_, _ = json.Marshal(struct { // want "using JSON with a struct that embeds a type of package time, such as time.Time, is not supported yet"
		time.Time
		N int
	}{})
}

func jsonText() {
	_, _ = json.Marshal(waitJSON(1)) // want "using JSON with MarshalJSON of waitJSON, which is async, is not supported yet"
	_, _ = json.Marshal(waitText(1)) // want "using JSON with MarshalText of waitText, which is async, is not supported yet"
	var w waitText
	_ = json.Unmarshal(nil, &w) // want "using JSON with UnmarshalText of waitText, which is async, is not supported yet"
}

func jsonV2() {
	_, _ = json.Marshal(time.Second)       // want "using JSON with time.Duration, which has no format in encoding/json/v2 (use a number or a string) is not supported yet"
	_, _ = json.Marshal(noJSON{})          // want "using JSON with a struct that has no exported fields is not supported yet"
	_, _ = json.Marshal(1, nil)            // want "json.Marshal with options is not supported yet"
	_ = json.Unmarshal(nil, new(int), nil) // want "json.Unmarshal with options, or with the results of another call is not supported yet"
	_, _ = json.Marshal(struct {           // want "the option case:ignore in JSON tags is not supported yet"
		N int `json:",case:ignore"`
	}{})
}

type noJSON struct{ n int }

func unmarshals[T any]() {
	var list []T
	_ = json.Unmarshal(nil, &list)
}

type boxJSON[T any] struct{ V T }

type zeroJSON[T any] struct {
	V T `json:",omitzero"`
}

type keyJSON[K comparable] struct{ M map[K]int }

func localJSON[T any](v T) {
	type local struct{ V T }
	_, _ = json.Marshal(local{v}) // want "using JSON with a type declared in a generic function is not supported yet"
}

func marshals[T any](v T) {
	_, _ = json.Marshal(v)
}

func encodes(v any) {
	_, _ = json.Marshal(v)                         // want "encoding an interface as JSON (use a struct instead) is not supported yet"
	_, _ = json.Marshal(usesNoJSON{})              // want "encoding an interface as JSON (use a struct instead) is not supported yet"
	_, _ = json.Marshal(boxJSON[any]{1})           // want "encoding an interface as JSON (use a struct instead) is not supported yet"
	_, _ = json.Marshal(boxJSON[time.Duration]{1}) // want "using JSON with time.Duration, which has no format in encoding/json/v2 (use a number or a string) is not supported yet"
	_, _ = json.Marshal(zeroJSON[int]{1})          // want "the option omitzero in the JSON tag of a field whose type is a type parameter is not supported yet"
	_, _ = json.Marshal(keyJSON[string]{})         // want "encoding map[K]int as JSON is not supported yet"
	_, _ = json.Marshal(map[string]any{"a": 1})    // want "encoding an interface as JSON (use a struct instead) is not supported yet"
	_, _ = json.Marshal(struct {                   // want "the string option in JSON tags is not supported yet"
		N int `json:",string"`
	}{})
	_, _ = json.Marshal(struct { // want "the omitzero option for a slice, or a struct with one, in JSON tags (use omitempty for a slice) is not supported yet"
		S []int `json:",omitzero"`
	}{})
	_, _ = json.Marshal(struct{ F func() }{}) // want "encoding func() as JSON is not supported yet"
	_, _ = json.Marshal(rawJSON{})            // want "encoding JSON with MarshalJSONTo is not supported yet"
	_, _ = json.Marshal(treeJSON{})           // want "using JSON with the recursive type treeJSON is not supported yet"
	var unknown any
	_ = json.Unmarshal(nil, &unknown)        // want "decoding JSON into any is not supported yet"
	_ = json.Unmarshal(nil, &anyJSON{})      // want "decoding JSON into any is not supported yet"
	_ = json.Unmarshal(nil, unknown)         // want "json.Unmarshal into something other than a pointer is not supported yet"
	_ = json.Unmarshal(nil, &boxJSON[any]{}) // want "decoding JSON into any is not supported yet"
	_ = json.Unmarshal(nil, &treeJSON{})     // want "using JSON with the recursive type treeJSON is not supported yet"
	var raw []rawJSON
	_ = json.Unmarshal(nil, &raw) // want "decoding JSON with UnmarshalJSONFrom is not supported yet"
	unmarshals[map[bool]int]()    // want "decoding JSON into map[bool]int is not supported yet"
	marshals(anyJSON{})           // want "encoding an interface as JSON (use a struct instead) is not supported yet"
	marshals(1)
}

func urls(u *url.URL, v url.Values) {
	_, _ = url.Parse("/a")  // want "url.Parse is not supported by esgo; use pkg.termer.net/esgo/weburl"
	_ = u.Query()           // want "url.URL.Query is not supported by esgo; use pkg.termer.net/esgo/weburl"
	_ = v.Get("a")          // want "url.Values.Get is not supported by esgo; use pkg.termer.net/esgo/weburl"
	_ = &url.URL{Path: "a"} // want "type url.URL is not supported by esgo; use pkg.termer.net/esgo/weburl"
	var zero url.URL        // want "type url.URL is not supported by esgo; use pkg.termer.net/esgo/weburl"
	_ = zero.Path
}

type loader struct{ c chan int }

func (l *loader) Load() string {
	<-l.c
	return ""
}

func (l *loader) Load2() string {
	<-l.c
	return ""
}

type load2 interface {
	//js:async
	Load2() string
}

func loads() bool {
	var v any = &loader{}
	_, async := v.(load2)
	_, other := v.(interface{ Load() int })
	return async && other
}

type syncLoad interface{ Load2() string }

type syncLoader struct{}

func (syncLoader) Load2() string { return "" }

type loaderHolder struct{ s syncLoad }

type embedsLoad struct{ load2 }

func twoLoads() (load2, error) { return &loader{}, nil }

func returnsLoad() syncLoad {
	return &loader{} // want "async method loader.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
}

func returnsLoads() (syncLoad, error) {
	return twoLoads() // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
}

func takesLoad(s syncLoad) {}

func takesLoads(s syncLoad, err error) {}

func storesLoad(c chan load2, m map[int]load2, seq func(func(load2) bool)) {
	var a load2 = &loader{}
	a = syncLoader{}
	var s syncLoad = &loader{} // want "async method loader.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	s = a                      // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	s = embedsLoad{a}          // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	s = syncLoader{}
	takesLoad(&loader{})   // want "async method loader.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	takesLoads(twoLoads()) // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	_ = loaderHolder{a}    // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	var t, err = twoLoads()
	s, err = twoLoads()  // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	s, _ = <-c           // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	s, _ = m[1]          // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	for _, s = range m { // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	}
	for s = range seq { // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	}
	select {
	case s = <-c: // want "async method load2.Load2 used where syncLoad expects a sync method; add //js:async to the interface's method"
	}
	println(s == &loader{})
	var unknown any = a
	_, _, _, _ = s, t, err, unknown
}

type cache struct {
	mu   sync.Mutex
	rw   sync.RWMutex
	m    map[string]int
	c    chan int
	next *cache
}

func (c *cache) load() int { return <-c.c }

func (c *cache) deferred() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.m != nil {
		time.Sleep(1) // want "time.Sleep waits while c.mu is locked; unlock it first, or use a channel with room for one value as the lock"
	}
	return c.load() // want "cache.load waits while c.mu is locked; unlock it first, or use a channel with room for one value as the lock"
}

func (c *cache) direct(cond bool) {
	c.rw.RLock()
	if cond {
		c.rw.RUnlock()
		time.Sleep(1)
		return
	}
	c.c <- 1        // want "channel send waits while c.rw is locked; unlock it first, or use a channel with room for one value as the lock"
	for range c.c { // want "channel receive waits while c.rw is locked; unlock it first, or use a channel with room for one value as the lock"
	}
	select { // want "select waits while c.rw is locked; unlock it first, or use a channel with room for one value as the lock"
	case <-c.c:
	case c.c <- 1:
	}
	c.rw.RUnlock()
	time.Sleep(1)
}

func (c *cache) literal() {
	defer func() {
		c.mu.Unlock()
	}()
	func() {
		c.next.mu.Lock()
		defer func() { c.next.mu.Unlock() }()
		<-c.c // want "channel receive waits while c.next.mu is locked; unlock it first, or use a channel with room for one value as the lock"
	}()
}

func (c *cache) group(wg *sync.WaitGroup) {
	c.mu.Lock()
	wg.Go(func() { time.Sleep(1) })
	wg.Wait() // want "sync.WaitGroup.Wait waits while c.mu is locked; unlock it first, or use a channel with room for one value as the lock"
	c.mu.Unlock()
	start := wg.Go
	start(slow) // want "async function used where a sync function is expected; use a named function type with //js:async"
}

// These do not wait while they hold the lock.

func (c *cache) before() {
	n := c.load()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m["a"] = n
	go c.load()
	go func() { time.Sleep(1) }()
	select {
	case <-c.c:
	default:
	}
}

func (c *cache) between(cond bool) {
	c.mu.Lock()
	for c.m == nil {
		c.mu.Unlock()
		time.Sleep(1)
		c.mu.Lock()
	}
	c.mu.Unlock()
	for {
		c.mu.Lock()
		if cond {
			c.mu.Unlock()
			break
		}
		c.mu.Unlock()
		time.Sleep(1)
	}
	time.Sleep(1)
}

func (c *cache) maybe(cond bool) {
	c.mu.Lock()
	switch {
	case cond:
		c.mu.Unlock()
	default:
		c.mu.Unlock()
	}
	time.Sleep(1)
	c.mu.Lock()
	c.waitLocked()
	c.mu.Unlock()
}

func (c *cache) waitLocked() {
	c.mu.Unlock()
	defer c.mu.Lock()
	time.Sleep(1)
}

func startsLocked(mu *sync.Mutex, f func()) {
	go func() {
		mu.Lock()
		f()
		mu.Unlock()
	}()
}

func startsStruct(f func(Plain)) { go func() { f(Plain{1}) }() }

func startsInLoop(seq func(func(int) bool), f func()) {
	go func() {
		for range seq {
			f()
		}
	}()
}

func startsOrCalls(now bool, f func()) {
	if now {
		f()
	} else {
		go f()
	}
}

func startsOther(f func()) {
	f = func() {}
	go f()
}

func startsLater(f func()) func() { return func() { f() } }

func starts(f func()) { go func() { f() }() }

func startsAll(mu *sync.Mutex) {
	starts(slow)
	startsLocked(mu, slow)               // want "async function used where a sync function is expected; use a named function type with //js:async"
	startsStruct(func(Plain) { slow() }) // want "async function used where a sync function is expected; use a named function type with //js:async"
	startsInLoop(nil, slow)              // want "async function used where a sync function is expected; use a named function type with //js:async"
	startsOrCalls(true, slow)            // want "async function used where a sync function is expected; use a named function type with //js:async"
	startsOther(slow)                    // want "async function used where a sync function is expected; use a named function type with //js:async"
	startsLater(slow)()                  // want "async function used where a sync function is expected; use a named function type with //js:async"
}

func (c *cache) deferredWait(wg *sync.WaitGroup) {
	c.mu.Lock()
	defer c.mu.Unlock()
	defer wg.Wait() // want "sync.WaitGroup.Wait waits while c.mu is locked; unlock it first, or use a channel with room for one value as the lock"
}

type numberError int

func (n numberError) Error() string { return "" }

func targets(err error, target any) {
	errors.As(err, target) // want "errors.As with a target that is not a pointer is not supported yet"
	var g Getter
	errors.As(err, &g)
	var n numberError
	errors.As(err, &n)
	var pn *numberError
	errors.As(err, &pn) // want "cannot check for type *numberError"
}

func asGeneric[E error](err error) bool {
	_, ok := errors.AsType[E](err)
	return ok
}

func asTypes(err error) {
	asGeneric[*notFoundError](err)
	asGeneric[numberError](err) // want "checking for numberError in a generic function is not supported yet"
	errors.AsType[numberError](err)
}

type notFoundError struct{}

func (e *notFoundError) Error() string { return "" }

type ownDone struct{ context.Context }

func (ownDone) Done() <-chan struct{} { return nil }

type embeds struct{ ownDone }

type likeContext interface {
	context.Context
	Other()
}

func (ownDone) Other() {}

func customContexts(ctx context.Context) {
	context.WithCancel(ownDone{ctx}) // want "ownDone cannot be a context, because it has its own method Done; embed a context without changing its methods"
	ctx = &embeds{}                  // want "*embeds cannot be a context, because it has its own method Done; embed a context without changing its methods"
	var c likeContext = ownDone{ctx} // want "ownDone cannot be a context, because it has its own method Done; embed a context without changing its methods"
	println(c.Err() == nil)
}

type emptyKey struct{}

type genericKey[T any] struct{}

func newKey() emptyKey { return emptyKey{} }

func contextOf[T any](ctx context.Context) any {
	return ctx.Value(genericKey[T]{}) // want "the key of a context cannot be of type genericKey[T], because its type arguments are not known here"
}

func contextKeys(ctx context.Context, k any) {
	ctx.Value(k)                   // want "the key of a context cannot be of type any, because esgo must know the type of the key"
	ctx.Value(Plain{1})            // want "the key of a context cannot be a struct with fields; use an empty struct or a pointer"
	ctx.Value(1.5)                 // want "the key of a context cannot be of type float64"
	ctx.Value(newKey())            // want "calling a function for the key of a context is not supported yet"
	context.WithValue(ctx, nil, 1) // want "the key of a context cannot be nil"
	_ = ctx.Value                  // want "using context.Context.Value without calling it is not supported yet"
	_ = context.WithValue          // want "using context.WithValue without calling it is not supported yet"
	contextOf[int](ctx)
}

type held[T any] struct{ V T }

func copiesHeld[T any](v held[T]) held[T] {
	w := v
	w.V = v.V
	return w
}

func comparesHeld[T comparable](a, b held[T]) bool { return a == b }

type heldArray struct{ A [2]int }

func holds() {
	copiesHeld(held[int]{})
	copiesHeld(held[Plain]{}) // want "copiesHeld keeps values of type Plain without copying them; use pointers, or add //js:ref to the type"
	comparesHeld(held[int]{}, held[int]{})
	comparesHeld(held[Plain]{}, held[Plain]{}) // want "comparesHeld compares values of type Plain, which is not supported yet"
	_ = held[heldArray]{} == held[heldArray]{} // want "comparing arrays is not supported yet"
}

type hasSlice struct {
	N int
	L []int
}

type waitZero struct{ N int }

func (w waitZero) IsZero() bool { time.Sleep(1); return true }

func jsonOmitZero() {
	_, _ = json.Marshal(struct { // want "the omitzero option for a slice, or a struct with one, in JSON tags (use omitempty for a slice) is not supported yet"
		H hasSlice `json:",omitzero"`
	}{})
	_, _ = json.Marshal(struct { // want "using JSON with IsZero of waitZero, which is async, is not supported yet"
		W waitZero `json:",omitzero"`
	}{})
}
