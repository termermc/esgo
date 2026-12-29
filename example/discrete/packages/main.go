package main

import "pkg.termer.net/esgo/example/discrete/packages/greet"

func main() {
	println(greet.Hello("Ann"))
	println(greet.Bonjour("Ann"))
	println(greet.Count())
}
