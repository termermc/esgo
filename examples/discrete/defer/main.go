package main

func cleanup() {
	defer println("closed")
	println("working")
}

func countdown() {
	for i := range 3 {
		defer println("deferred", i)
	}
	println("loop done")
}

func safely(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = "recovered: " + r.(string)
		}
	}()
	f()
	return "fine"
}

func main() {
	cleanup()
	countdown()
	println(safely(func() {}))
	println(safely(func() { panic("oh no") }))
}
