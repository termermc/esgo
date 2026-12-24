// Package sync is esgo's version of the standard library package.
package sync

type Locker interface {
	Lock()
	Unlock()
}

// Mutex does not wait, so that functions that use it need not be async. Only code that
// waits while it holds the lock can cause a panic, since nothing else runs in between.
type Mutex struct{ locked bool }

func (m *Mutex) TryLock() bool {
	free := !m.locked
	m.locked = true
	return free
}

func (m *Mutex) Lock() {
	if !m.TryLock() {
		panic(isLocked)
	}
}

func (m *Mutex) Unlock() {
	if !m.locked {
		panic(notLocked)
	}
	m.locked = false
}

const (
	isLocked  = "sync: already locked, and Lock cannot wait in JavaScript; use a channel to hold a lock while waiting"
	notLocked = "sync: unlock of unlocked mutex"
)

// RWMutex does not wait either.
type RWMutex struct {
	readers int // or -1 if it is locked for writing
}

func (m *RWMutex) TryLock() bool {
	if m.readers != 0 {
		return false
	}
	m.readers = -1
	return true
}

func (m *RWMutex) Lock() {
	if !m.TryLock() {
		panic(isLocked)
	}
}

func (m *RWMutex) Unlock() {
	if m.readers >= 0 {
		panic(notLocked)
	}
	m.readers = 0
}

func (m *RWMutex) TryRLock() bool {
	if m.readers < 0 {
		return false
	}
	m.readers++
	return true
}

func (m *RWMutex) RLock() {
	if !m.TryRLock() {
		panic(isLocked)
	}
}

func (m *RWMutex) RUnlock() {
	if m.readers <= 0 {
		panic(notLocked)
	}
	m.readers--
}

type Once struct{ done bool }

func (o *Once) Do(f func()) {
	if !o.done {
		o.done = true
		f()
	}
}

func OnceValue[T any](f func() T) func() T {
	done := false
	var value T
	return func() T {
		if !done {
			value = f()
			done = true
		}
		return value
	}
}

// Pool keeps every value, since JavaScript cannot tell when memory is low.
type Pool struct {
	New   func() any
	items []any
}

func (p *Pool) Get() any {
	if n := len(p.items); n > 0 {
		x := p.items[n-1]
		p.items = p.items[:n-1]
		return x
	}
	if p.New != nil {
		return p.New()
	}
	return nil
}

func (p *Pool) Put(x any) {
	if x != nil {
		p.items = append(p.items, x)
	}
}

type WaitGroup struct {
	n       int
	waiters []func() // each makes a call of Wait return
}

// suspend waits until the function that it adds to waiters is called.
//
//js:polyfill
//js:async
func suspend(waiters []func())

func (wg *WaitGroup) Add(delta int) {
	wg.n += delta
	if wg.n < 0 {
		panic("sync: negative WaitGroup counter")
	}
	if wg.n == 0 {
		for _, f := range wg.waiters {
			f()
		}
		wg.waiters = nil
	}
}

func (wg *WaitGroup) Done() { wg.Add(-1) }

func (wg *WaitGroup) Wait() {
	if wg.n > 0 {
		suspend(wg.waiters)
	}
}

// Go does not call Done if f panics, as in Go, where that ends the program.
func (wg *WaitGroup) Go(f func()) {
	wg.Add(1)
	go func() {
		f()
		wg.Done()
	}()
}
