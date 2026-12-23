package main

import (
	"errors"
	"time"

	"pkg.termer.net/esgo/examples/meta"
)

func double(n int) meta.Promise[int] {
	return meta.Async(func() int {
		time.Sleep(5 * time.Millisecond)
		if n > 10 {
			panic(errors.New("too big"))
		}
		return n * 2
	})
}

// Calls Await, so it is async.
func total(ns []int) int {
	sum := 0
	for _, n := range ns {
		sum += meta.Await(double(n))
	}
	return sum
}

// Calls total, so it is async too.
func report() string {
	if total([]int{1, 2, 3}) == 12 {
		return "twelve"
	}
	return "wrong"
}

//js:sync
func label(s string) string {
	return "result: " + s
}

func main() {
	println(label(report()))

	_, err := meta.TryAwait(double(11))
	println(err.Error())
}
