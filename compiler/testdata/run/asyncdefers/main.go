// Command asyncdefers defers calls that wait.
package main

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"sync"
	"time"
)

func say(s string) {
	time.Sleep(time.Millisecond)
	println(s)
}

func several() int {
	defer say("last")
	defer println("sync")
	defer func() {
		say("literal")
		println("still literal")
	}()
	println("body")
	return 5
}

func named(wg *sync.WaitGroup) (n int, err error) {
	wg.Go(func() { say("task"); n++ })
	defer wg.Wait()
	return 1, errors.New("named")
}

func recovers() (err error) {
	defer func() {
		if r := recover(); r != nil {
			time.Sleep(time.Millisecond)
			err = errors.New(r.(string))
		}
	}()
	defer say("before recover")
	panic("oops")
}

func replaces() {
	defer func() { println(recover().(string)) }()
	defer func() {
		say("panics")
		panic("second")
	}()
	panic("first")
}

func loop() {
	for i := range 3 {
		defer func(n int) {
			time.Sleep(time.Millisecond)
			println("loop", n)
		}(i)
	}
	for _, s := range []string{"a", "b"} {
		if s == "b" {
			return
		}
		defer say(s)
	}
}

// waiter does not wait while it holds the lock, since mu is unlocked first.
func waiter(mu *sync.Mutex, wg *sync.WaitGroup) bool {
	defer wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	return mu.TryLock()
}

// quick runs only calls that do not wait while it holds the lock, so nothing else runs.
func quick(mu *sync.Mutex, slow bool) {
	if slow {
		defer say("quick")
	}
	mu.Lock()
	defer mu.Unlock()
	defer func() {}()
	defer several2()
}

func several2() int { return 2 }

func main() {
	println(several())
	var wg sync.WaitGroup
	n, err := named(&wg)
	println(n, err.Error())
	println(recovers().Error())
	replaces()
	loop()

	var mu sync.Mutex
	wg.Go(func() { say("waited") })
	println(waiter(&mu, &wg))
	for i := range 3 {
		wg.Go(func() { quick(&mu, i == 0) })
	}
	wg.Wait()

	// NaN comes before other numbers.
	nan := math.NaN()
	println(cmp.Compare(nan, 1), cmp.Compare(1, nan), cmp.Compare(nan, nan), cmp.Compare(nan, math.Inf(-1)), cmp.Compare("a", "b"))
	println(cmp.Less(nan, 1), cmp.Less(1, nan), cmp.Less(nan, nan), cmp.Less(1, 2), cmp.Less("b", "a"))
	list := []float64{3, nan, 1, nan, -1}
	println(math.IsNaN(slices.Max(list)), math.IsNaN(slices.Min(list)), slices.Max([]float64{1, 3, 2}), slices.Min([]string{"b", "a"}))
	slices.Sort(list)
	println(math.IsNaN(list[0]), math.IsNaN(list[1]), list[2], list[3], list[4])
}
