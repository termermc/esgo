package main

import (
	"context"
	"time"
)

func try(c chan int) (string, int) {
	select {
	case v := <-c:
		return "got", v
	default:
		return "empty", 0
	}
}

func offer(c chan int, v int) bool {
	select {
	case c <- v:
		return true
	default:
	}
	return false
}

func merge(a, b chan int) (sum int) {
	for a != nil || b != nil {
		select {
		case v, ok := <-a:
			if !ok {
				a = nil
				break
			}
			sum += v
		case v, ok := <-b:
			if !ok {
				b = nil
				continue
			}
			sum += v * 100
		}
	}
	return sum
}

func worker(ctx context.Context, jobs chan int, done chan string) {
	n := 0
	for {
		select {
		case <-ctx.Done():
			done <- "stopped"
			return
		case j := <-jobs:
			n += j
			done <- "job"
		}
	}
}

func main() {
	c := make(chan int, 1)
	println(try(c))
	println(offer(c, 5), offer(c, 6))
	println(try(c))

	a, b := make(chan int), make(chan int)
	go func() {
		for i := range 3 {
			a <- i
		}
		close(a)
	}()
	go func() {
		b <- 1
		b <- 2
		close(b)
	}()
	println(merge(a, b))

	ctx, cancel := context.WithCancel(context.Background())
	jobs, done := make(chan int), make(chan string)
	go worker(ctx, jobs, done)
	jobs <- 1
	println(<-done)
	jobs <- 2
	println(<-done)
	cancel()
	println(<-done)

	select {
	case <-make(chan int):
		println("never")
	case <-time.After(5 * time.Millisecond):
		println("timeout")
	}

	// Sending to a receiver that waits in a select.
	r := make(chan int)
	result := make(chan int)
	go func() {
		var v int
		var ok bool
		select {
		case v, ok = <-r:
		case <-time.After(time.Second):
		}
		println(ok)
		result <- v
	}()
	time.Sleep(time.Millisecond)
	select {
	case r <- 8:
	case r <- 8:
	}
	println(<-result)

	closed := make(chan int)
	close(closed)
	select {
	case v, ok := <-closed:
		println(v, ok)
	}
	defer func() { println(recover() != nil) }()
	select {
	case closed <- 1:
	default:
	}
}
