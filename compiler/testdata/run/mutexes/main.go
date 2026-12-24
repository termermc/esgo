package main

import (
	"sync"
	"time"
)

type counter struct {
	mu sync.Mutex
	m  map[string]int
}

func (c *counter) Add(k string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m[k]++
	return c.m[k]
}

// adder is a sync interface, which counter could not implement if Lock waited.
type adder interface{ Add(k string) int }

type store struct {
	sync.RWMutex
	list []int
}

func (s *store) sum() (n int) {
	s.RLock()
	defer s.RUnlock()
	for _, v := range s.list {
		n += v
	}
	return n
}

func (s *store) push(v int) {
	s.Lock()
	s.list = append(s.list, v)
	s.Unlock()
}

func with(l sync.Locker, f func()) {
	l.Lock()
	defer l.Unlock()
	f()
}

type client struct {
	busy      chan struct{}
	token     string
	refreshes int
}

func (c *client) Token() string {
	c.busy <- struct{}{}
	defer func() { <-c.busy }()
	if c.token == "" {
		time.Sleep(5 * time.Millisecond)
		c.refreshes++
		c.token = "new"
	}
	return c.token
}

var global sync.Mutex

func main() {
	c := &counter{m: map[string]int{}}
	done := make(chan bool, 3)
	for range 3 {
		go func() {
			c.Add("a")
			time.Sleep(time.Millisecond)
			c.Add("a")
			done <- true
		}()
	}
	for range 3 {
		<-done
	}
	println(adder(c).Add("a"))

	s := &store{}
	s.push(1)
	s.push(2)
	println(s.sum())
	with(s, func() { println(s.TryLock(), s.TryRLock()) })
	println(s.TryRLock(), s.TryRLock(), s.TryLock())
	s.RUnlock()
	println(s.TryLock())
	s.RUnlock()
	println(s.TryLock(), s.TryRLock())

	with(&global, func() { println(global.TryLock()) })
	println(global.TryLock(), global.TryLock())
	global.Unlock()

	// A panic unlocks it.
	func() {
		defer func() { println(recover().(string)) }()
		with(&global, func() { panic("oh") })
	}()
	println(global.TryLock())

	a := &client{busy: make(chan struct{}, 1)}
	tokens := make(chan string, 3)
	for range 3 {
		go func() { tokens <- a.Token() }()
	}
	println(<-tokens, <-tokens, <-tokens, a.refreshes)
}
