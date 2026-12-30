// Package context is esgo's version of the standard library package.
package context

import (
	"errors"
	"syscall/js"
	"time"
)

type Context interface {
	Deadline() (deadline time.Time, ok bool)
	Done() <-chan struct{}
	Err() error
	// Value gets a key that the compiler has changed, so that === compares it. See
	// contextKey in package compiler.
	Value(key any) any
}

type CancelFunc func()

type CancelCauseFunc func(cause error)

var Canceled = errors.New("context canceled")

var DeadlineExceeded error = deadlineError{}

type deadlineError struct{}

func (deadlineError) Error() string   { return "context deadline exceeded" }
func (deadlineError) Timeout() bool   { return true }
func (deadlineError) Temporary() bool { return true }

// background is also what WithoutCancel returns, and then has a parent.
//
//js:typed
type background struct{ parent Context }

func (*background) Deadline() (deadline time.Time, ok bool) { return }
func (*background) Done() <-chan struct{}                   { return nil }
func (*background) Err() error                              { return nil }

func (b *background) Value(key any) any {
	if b.parent == nil || js.ValueOf(key).Equal(js.ValueOf(nearestKey)) {
		return nil
	}
	return b.parent.Value(key)
}

func Background() Context { return &background{} }

func TODO() Context { return &background{} }

func WithoutCancel(parent Context) Context { return &background{parent} }

// valued is a context with one more value than its parent.
//
//js:typed
type valued struct {
	parent Context
	key    js.Value
	value  any
}

func (v *valued) Deadline() (time.Time, bool) { return v.parent.Deadline() }
func (v *valued) Done() <-chan struct{}       { return v.parent.Done() }
func (v *valued) Err() error                  { return v.parent.Err() }

func (v *valued) Value(key any) any {
	if v.key.Equal(js.ValueOf(key)) {
		return v.value
	}
	return v.parent.Value(key)
}

func WithValue(parent Context, key, val any) Context {
	return &valued{parent, js.ValueOf(key), val}
}

//js:typed
type canceler struct {
	from     Context
	parent   *canceler
	kids     map[*canceler]bool
	err      error
	cause    error
	deadline time.Time // or zero, for that of from
	done     chan struct{}
	close    func() // closes done, if anything asked for it
}

func (c *canceler) Deadline() (time.Time, bool) {
	if !c.deadline.IsZero() {
		return c.deadline, true
	}
	return c.from.Deadline()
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

// nearestKey is the key with which a canceler returns itself.
var nearestKey = &struct{ x int }{}

func (c *canceler) Value(key any) any {
	if js.ValueOf(key).Equal(js.ValueOf(nearestKey)) {
		return c
	}
	return c.from.Value(key)
}

// nearest returns the canceler that decides when ctx is done, or nil if it never is. Types
// outside of this package can embed a context, but the compiler does not let them have methods
// of their own for it.
func nearest(ctx Context) *canceler {
	c, _ := ctx.Value(nearestKey).(*canceler)
	return c
}

func (c *canceler) cancel(err, cause error) {
	if c.err != nil {
		return
	}
	if cause == nil {
		cause = err
	}
	c.err, c.cause = err, cause
	if c.close != nil {
		c.close()
	}
	for kid := range c.kids {
		kid.cancel(err, cause)
	}
	c.kids = nil
	if c.parent != nil {
		delete(c.parent.kids, c)
	}
}

func newCanceler(parent Context) *canceler {
	c := &canceler{from: parent}
	p := nearest(parent)
	if p == nil {
		return c
	}
	if p.err != nil {
		c.err, c.cause = p.err, p.cause
		return c
	}
	if p.kids == nil {
		p.kids = map[*canceler]bool{}
	}
	p.kids[c] = true
	c.parent = p
	return c
}

func Cause(ctx Context) error {
	if c := nearest(ctx); c != nil && c.err != nil {
		return c.cause
	}
	return ctx.Err()
}

func WithCancel(parent Context) (Context, CancelFunc) {
	c := newCanceler(parent)
	return c, func() { c.cancel(Canceled, nil) }
}

func WithCancelCause(parent Context) (Context, CancelCauseFunc) {
	c := newCanceler(parent)
	return c, func(cause error) { c.cancel(Canceled, cause) }
}

func WithTimeout(parent Context, timeout time.Duration) (Context, CancelFunc) {
	return WithDeadlineCause(parent, time.Now().Add(timeout), nil)
}

func WithTimeoutCause(parent Context, timeout time.Duration, cause error) (Context, CancelFunc) {
	return WithDeadlineCause(parent, time.Now().Add(timeout), cause)
}

func WithDeadline(parent Context, d time.Time) (Context, CancelFunc) {
	return WithDeadlineCause(parent, d, nil)
}

// maxTimer is less than what fits in 32 bits as milliseconds. Browsers call longer timers at
// once.
const maxTimer = 24 * 24 * 3600 * 1e9

func WithDeadlineCause(parent Context, d time.Time, cause error) (Context, CancelFunc) {
	if first, ok := parent.Deadline(); ok && first.Before(d) {
		return WithCancel(parent)
	}
	c := newCanceler(parent)
	c.deadline = d
	var timer *time.Timer
	var wait func()
	wait = func() {
		left := time.Until(d)
		if left > maxTimer {
			timer = time.AfterFunc(maxTimer, wait)
		} else if left > 0 {
			timer = time.AfterFunc(left, func() { c.cancel(DeadlineExceeded, cause) })
		} else {
			c.cancel(DeadlineExceeded, cause)
		}
	}
	if c.err == nil {
		wait()
	}
	return c, func() {
		if timer != nil {
			timer.Stop()
		}
		c.cancel(Canceled, nil)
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
		c.cancel(Canceled, nil)
		return true
	}
}
