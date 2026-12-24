// Package context is esgo's version of the standard library package. It has no
// values or deadlines, but contexts can still time out.
package context

import (
	"errors"
	"time"
)

type Context interface {
	Done() <-chan struct{}
	Err() error
}

type CancelFunc func()

var Canceled = errors.New("context canceled")

var DeadlineExceeded error = deadlineError{}

type deadlineError struct{}

func (deadlineError) Error() string { return "context deadline exceeded" }

//js:typed
type background struct{}

func (*background) Done() <-chan struct{} { return nil }
func (*background) Err() error            { return nil }

func Background() Context { return &background{} }

func TODO() Context { return &background{} }

//js:typed
type canceler struct {
	parent *canceler
	kids   map[*canceler]bool
	err    error
	done   chan struct{}
	close  func() // closes done, if anything asked for it
}

func (c *canceler) Done() <-chan struct{} {
	if c.done == nil {
		done := make(chan struct{})
		c.done = done
		c.close = func() { close(done) }
		if c.err != nil {
			c.close()
		}
	}
	return c.done
}

func (c *canceler) Err() error { return c.err }

func (c *canceler) cancel(err error) {
	if c.err != nil {
		return
	}
	c.err = err
	if c.close != nil {
		c.close()
	}
	for kid := range c.kids {
		kid.cancel(err)
	}
	c.kids = nil
	if c.parent != nil {
		delete(c.parent.kids, c)
	}
}

func newCanceler(parent Context) *canceler {
	c := &canceler{}
	if p, ok := parent.(*canceler); ok {
		if p.err != nil {
			c.err = p.err
			return c
		}
		if p.kids == nil {
			p.kids = map[*canceler]bool{}
		}
		p.kids[c] = true
		c.parent = p
	} else if _, ok := parent.(*background); !ok {
		panic("context: a parent of a custom type is not supported")
	}
	return c
}

func WithCancel(parent Context) (Context, CancelFunc) {
	c := newCanceler(parent)
	return c, func() { c.cancel(Canceled) }
}

func WithTimeout(parent Context, timeout time.Duration) (Context, CancelFunc) {
	c := newCanceler(parent)
	timer := time.AfterFunc(timeout, func() { c.cancel(DeadlineExceeded) })
	return c, func() {
		timer.Stop()
		c.cancel(Canceled)
	}
}

// AfterFunc calls f in a goroutine once ctx is done, unless stop was called before.
func AfterFunc(ctx Context, f func()) (stop func() bool) {
	c := newCanceler(ctx)
	called := false
	run := func() {
		called = true
		go f()
	}
	if c.err != nil {
		run()
	} else {
		c.close = run
	}
	return func() bool {
		if called || c.err != nil {
			return false
		}
		c.close = nil
		c.cancel(Canceled)
		return true
	}
}
