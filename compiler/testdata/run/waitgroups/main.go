package main

import (
	"sync"
	"time"
)

type pool struct {
	wg      sync.WaitGroup
	mu      sync.Mutex
	results map[int]int
}

func (p *pool) work(n int) {
	defer p.wg.Done()
	time.Sleep(time.Duration(n) * time.Millisecond)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.results[n] = n * n
}

func sleep() { time.Sleep(time.Millisecond) }

func quick() {}

func all(fs ...func() int) []int {
	out := make([]int, len(fs))
	var wg sync.WaitGroup
	for i, f := range fs {
		wg.Go(func() {
			time.Sleep(time.Duration(len(fs)-i) * time.Millisecond)
			out[i] = f()
		})
	}
	wg.Wait()
	return out
}

func deferred() *sync.WaitGroup {
	wg := &sync.WaitGroup{}
	wg.Go(sleep)
	defer wg.Wait()
	return wg
}

func main() {
	p := &pool{results: map[int]int{}}
	for i := range 4 {
		p.wg.Add(1)
		go p.work(i)
	}
	p.wg.Wait()
	println(len(p.results), p.results[3])

	for _, v := range all(func() int { return 1 }, func() int { return 2 }, func() int { return 3 }) {
		println(v)
	}

	// Waiting when there is nothing to wait for, and using it again.
	var wg sync.WaitGroup
	wg.Wait()
	wg.Go(quick)
	wg.Go(sleep)
	wg.Wait()
	n := 0
	wg.Go(func() {
		sleep()
		wg.Go(func() {
			sleep()
			n++
		})
		n++
	})
	wg.Wait()
	println(n)
	deferred().Wait()

	// Several goroutines can wait for the same one.
	var start, end sync.WaitGroup
	start.Add(2)
	for range 3 {
		end.Go(func() {
			start.Wait()
			n++
		})
	}
	sleep()
	println(n)
	start.Add(-1)
	start.Done()
	end.Wait()
	println(n)

	func() {
		defer func() { println(recover().(string)) }()
		wg.Done()
	}()
}
