package main

import "pkg.termer.net/esgo/examples/discrete/packages/greet"

func main() {
	println(greet.Hello("Ann"))
	println(greet.Bonjour("Ann"))
	println(greet.Count())
}
