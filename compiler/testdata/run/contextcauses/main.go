// Command contextcauses tests deadlines, causes, and WithoutCancel.
package main

import (
	"context"
	"errors"
	"time"
)

type key struct{}

type request struct {
	context.Context
	name string
}

var (
	errOwn   = errors.New("own")
	errLate  = errors.New("late")
	errInner = errors.New("inner")
)

func show(name string, ctx context.Context) {
	err, cause := "none", "none"
	if ctx.Err() != nil {
		err, cause = ctx.Err().Error(), context.Cause(ctx).Error()
	}
	println(name, err, "|", cause)
}

func causes() {
	root := context.Background()
	show("background", root)
	ctx, cancel := context.WithCancelCause(root)
	child, stop := context.WithCancelCause(context.WithValue(ctx, key{}, "v"))
	other, stopOther := context.WithCancel(ctx)
	defer stopOther()
	stop(errInner)
	show("inner", child)
	show("outer", ctx)
	cancel(errOwn)
	cancel(errLate)
	show("canceled", ctx)
	show("child before", child)
	show("child", other)
	show("value", context.WithValue(other, key{}, "w"))
	late, stopLate := context.WithCancel(ctx)
	defer stopLate()
	show("made later", late)
	println(errors.Is(context.Cause(late), errOwn), late.Err() == context.Canceled)

	none, cancelNone := context.WithCancelCause(root)
	cancelNone(nil)
	show("no cause", none)
	plain, cancelPlain := context.WithCancel(root)
	cancelPlain()
	show("plain", plain)
}

func deadlines() {
	root := context.Background()
	_, ok := root.Deadline()
	println("none", ok)
	soon := time.Now().Add(300 * time.Millisecond)
	ctx, cancel := context.WithDeadline(root, soon)
	defer cancel()
	d, ok := ctx.Deadline()
	println(d.Equal(soon), ok)

	// A later deadline does not matter.
	longer, stop := context.WithTimeoutCause(context.WithValue(ctx, key{}, 1), time.Hour, errLate)
	defer stop()
	d, ok = longer.Deadline()
	println(d.Equal(soon), ok)
	// An earlier one does.
	earlier, stopEarlier := context.WithDeadlineCause(ctx, soon.Add(-200*time.Millisecond), errOwn)
	defer stopEarlier()
	d, _ = earlier.Deadline()
	println(d.Before(soon))
	show("before", earlier)
	<-earlier.Done()
	show("earlier", earlier)
	show("not yet", ctx)
	<-longer.Done()
	show("both", ctx)
	show("longer", longer)
	println(time.Now().Before(soon.Add(-5 * time.Millisecond))) // browsers can be a bit early

	past, stopPast := context.WithDeadlineCause(root, time.Now().Add(-time.Second), errLate)
	show("past", past)
	stopPast()
	show("still", past)
	zero, stopZero := context.WithTimeout(root, 0)
	defer stopZero()
	show("zero", zero)

	// Longer than what a timer in a browser can wait.
	far, stopFar := context.WithTimeout(root, 60*24*time.Hour)
	time.Sleep(5 * time.Millisecond)
	show("far", far)
	stopFar()
	show("stopped", far)

	timeout, isTimeout := context.DeadlineExceeded.(interface{ Timeout() bool })
	println(isTimeout && timeout.Timeout())
}

func without() {
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), key{}, "v"), time.Hour)
	free := context.WithoutCancel(ctx)
	child, stop := context.WithCancel(free)
	cancel()
	show("parent", ctx)
	show("free", free)
	show("child", child)
	_, ok := free.Deadline()
	v, _ := child.Value(key{}).(string)
	println(ok, v, free.Done() == nil)
	stop()
	show("child", child)
}

func embedded() {
	ctx, cancel := context.WithCancelCause(context.WithValue(context.Background(), key{}, "v"))
	r := &request{ctx, "r"}
	child, stop := context.WithTimeout(r, time.Hour)
	defer stop()
	called := make(chan bool)
	context.AfterFunc(r, func() { called <- true })
	v, _ := child.Value(key{}).(string)
	println(r.name, v)
	cancel(errOwn)
	show("embedded", r)
	show("child", child)
	println(<-called)
	free, stopFree := context.WithCancel(request{context.Background(), "x"})
	show("never", free)
	stopFree()
	show("stopped", free)
}

func main() {
	causes()
	deadlines()
	without()
	embedded()
}
