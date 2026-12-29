package main

func produce(n int, out chan<- int) {
	for i := range n {
		out <- i * 10
	}
	close(out)
}

func main() {
	ch := make(chan int)
	go produce(3, ch)
	for v := range ch {
		println(v)
	}

	done := make(chan string, 1)
	go func() { done <- "finished" }()
	println(<-done)

	v, ok := <-ch
	println(v, ok)
}
