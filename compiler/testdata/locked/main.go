// Command locked locks mutexes that are locked already, which panics in esgo and waits
// in Go.
package main

import (
	"sync"
	"time"
)

type state struct {
	mu sync.Mutex
	rw sync.RWMutex
	n  int
}

// hold calls wait with the lock held.
func (s *state) hold(l sync.Locker, wait func()) {
	l.Lock()
	wait()
	l.Unlock()
}

func try(name string, f func()) {
	defer func() {
		if r := recover(); r != nil {
			println(name, r.(string))
		} else {
			println(name, "ok")
		}
	}()
	f()
}

func main() {
	s := &state{}
	go func() {
		s.lock()
		time.Sleep(10 * time.Millisecond)
		s.n++
		s.mu.Unlock()
	}()
	try("while waiting", s.mu.Lock)
	time.Sleep(50 * time.Millisecond)
	try("after", s.mu.Lock)
	println(s.n)

	s.hold(&s.rw, func() {
		try("read", s.rw.RLock)
		try("write", s.rw.Lock)
	})
	s.rw.RLock()
	try("write while reading", s.rw.Lock)
	try("read while reading", s.rw.RLock)
	s.rw.RUnlock()
	s.rw.RUnlock()
	try("read unlock", s.rw.RUnlock)
	try("write unlock", s.rw.Unlock)
	s.mu.Unlock()
	try("unlock", s.mu.Unlock)
}

func (s *state) lock() { s.mu.Lock() }
