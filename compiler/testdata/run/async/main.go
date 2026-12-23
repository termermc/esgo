package main

import "time"

type Job struct{ ID int }

//js:async
type Task func() int

func slow(n int) int {
	time.Sleep(time.Duration(n) * time.Millisecond)
	return n * 2
}

func worker(in <-chan int, out chan<- int) {
	for n := range in {
		out <- slow(n)
	}
	close(out)
}

func run(t Task) int { return t() }

func produce(ch chan string) {
	for _, s := range []string{"a", "b", "c"} {
		ch <- s
	}
	close(ch)
}

func main() {
	println(slow(2))
	in, out := make(chan int), make(chan int)
	go worker(in, out)
	go func() {
		for i := range 3 {
			in <- i
		}
		close(in)
	}()
	for v := range out {
		println(v)
	}
	ch := make(chan string, 1)
	go produce(ch)
	for {
		s, ok := <-ch
		if !ok {
			break
		}
		println(s)
	}
	println(run(func() int { return slow(1) }))
	done := make(chan bool)
	go func() {
		defer close(done)
		time.Sleep(time.Millisecond)
		println("done")
	}()
	<-done
	buf := make(chan int, 3)
	buf <- 1
	buf <- 2
	println(len(buf), <-buf, <-buf)
	jobs := []Job{{1}, {2}}
	total := 0
	for _, j := range jobs {
		total += slow(j.ID)
	}
	println(total)
	if x := slow(1) + slow(2); x > 5 {
		println("sum", x)
	}
}
