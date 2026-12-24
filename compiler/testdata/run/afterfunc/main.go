// Command afterfunc tests context.AfterFunc.
package main

import (
	"context"
	"time"
)

func main() {
	wait := func() { time.Sleep(10 * time.Millisecond) }

	ctx, cancel := context.WithCancel(context.Background())
	stop := context.AfterFunc(ctx, func() { println("called") })
	stopped := context.AfterFunc(ctx, func() { println("never") })
	println(stopped(), stopped())
	wait()
	println("before")
	cancel()
	wait()
	cancel()
	println(stop(), stopped())

	late := context.AfterFunc(ctx, func() { println("late") })
	wait()
	println(late())

	parent, cancelParent := context.WithCancel(context.Background())
	child, cancelChild := context.WithCancel(parent)
	context.AfterFunc(child, func() { println("from the parent", child.Err() == context.Canceled) })
	cancelParent()
	wait()
	cancelChild()

	timeout, cancelTimeout := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancelTimeout()
	done := make(chan bool)
	context.AfterFunc(timeout, func() {
		go func() {
			time.Sleep(time.Millisecond)
			println(timeout.Err() == context.DeadlineExceeded)
			done <- true
		}()
	})
	<-done
	println(context.AfterFunc(context.Background(), func() {})())
}
