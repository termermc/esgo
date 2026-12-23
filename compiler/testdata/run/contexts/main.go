// Command contexts tests the context package.
package main

import (
	"context"
	"errors"
	"time"
)

func wait(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func main() {
	root := context.Background()
	println(root.Err() == nil)
	ctx, cancel := context.WithCancel(root)
	child, stop := context.WithCancel(ctx)
	other, stopOther := context.WithCancel(ctx)
	defer stopOther()
	println(ctx.Err() == nil, child.Err() == nil)
	stop()
	stop()
	println(ctx.Err() == nil, child.Err() == context.Canceled, other.Err() == nil)
	time.AfterFunc(5*time.Millisecond, cancel)
	println(wait(other).Error())
	println(wait(ctx).Error(), wait(child) == context.Canceled)
	late, stopLate := context.WithCancel(ctx)
	defer stopLate()
	println(late.Err() == context.Canceled, errors.Is(wait(late), context.Canceled))

	slow, stopSlow := context.WithTimeout(root, 5*time.Millisecond)
	defer stopSlow()
	println(slow.Err() == nil)
	println(wait(slow).Error(), errors.Is(slow.Err(), context.DeadlineExceeded))
	fast, stopFast := context.WithTimeout(root, time.Hour)
	stopFast()
	println(fast.Err().Error())
}
