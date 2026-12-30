// Command tasks passes functions that wait to functions that start them in a goroutine.
package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

func slow() { time.Sleep(time.Millisecond) }

func quick() {}

func start(f func()) { go f() }

// again only passes f on.
func again(f func()) {
	if f != nil {
		start((f))
	}
}

// group is like errgroup.Group.
type group struct {
	wg   sync.WaitGroup
	once sync.Once
	err  error
}

func (g *group) Go(f func() error) {
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		if err := f(); err != nil {
			g.once.Do(func() { g.err = err })
		}
	}()
}

func (g *group) Wait() error {
	g.wg.Wait()
	return g.err
}

func result[T any](f func(int) T) chan T {
	c := make(chan T, 1)
	var wg sync.WaitGroup
	wg.Go(func() { c <- f(3) })
	return c
}

// locked calls f with a lock held, so f stays sync and the calls do not overlap.
func locked(wg *sync.WaitGroup, mu *sync.Mutex, f func()) {
	wg.Go(func() {
		mu.Lock()
		defer mu.Unlock()
		f()
	})
}

type point struct{ x int }

// moved uses a struct that changes later, so f stays sync.
func moved(f func(point)) {
	p := point{1}
	go func() { f(p) }()
	p.x++
}

type starter interface{ Start(f task) }

//js:async
type task func()

type runner struct{ last task }

func (r *runner) Start(f task) {
	r.last = f
	go f()
}

func main() {
	done := make(chan string)
	start(func() { slow(); done <- "start" })
	println(<-done)
	again(func() { slow(); done <- "again" })
	println(<-done)
	again(nil)
	again(quick)

	g := &group{}
	n := 0
	for i := range 3 {
		g.Go(func() error {
			time.Sleep(time.Duration(i) * 100 * time.Millisecond)
			n++
			if i > 0 {
				return errors.New([]string{"zero", "one", "two"}[i])
			}
			return nil
		})
	}
	println(g.Wait().Error(), n)

	println(<-result(func(n int) int { slow(); return n * 2 }), <-result(func(int) string { return "sync" }))

	var wg sync.WaitGroup
	var mu sync.Mutex
	for range 3 {
		locked(&wg, &mu, func() { n++ })
	}
	wg.Wait()
	println(n)
	moved(func(p point) { println(p.x > 0) })

	time.AfterFunc(time.Millisecond, func() { slow(); done <- "timer" })
	println(<-done)
	ctx, cancel := context.WithCancel(context.Background())
	context.AfterFunc(ctx, func() { slow(); done <- "context" })
	cancel()
	println(<-done)

	r := &runner{}
	starter(r).Start(func() { slow(); done <- "annotated" })
	println(<-done)
	go r.last()
	println(<-done)
}
