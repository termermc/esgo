package main

import (
	//js:dynamic
	"pkg.termer.net/esgo/examples/discrete/dynamic/charts"
	//js:dynamic
	"pkg.termer.net/esgo/examples/discrete/dynamic/settings"
	"pkg.termer.net/esgo/meta"
)

// MustDyn panics if a package cannot be loaded.
func reset() {
	meta.MustDyn(func() {
		settings.Reset()
	})
}

// Dyn returns an error instead. Results leave the closure through variables.
func show(p settings.Props) (string, error) {
	text := ""
	err := meta.Dyn(func() {
		text = settings.Show(p)
	})
	return text, err
}

// All packages that the closure uses load at the same time.
func both(p settings.Props) {
	meta.MustDyn(func() {
		title := settings.Show(p)
		println(title, charts.Bar(1))
	})
}

// A return leaves the closure, as in Go.
func bar(n int) {
	meta.MustDyn(func() {
		if n > settings.MaxItems {
			println("too long")
			return
		}
		println(charts.Bar(n))
	})
}

func main() {
	p := settings.Props{Title: "Items", Items: make([]int, settings.MaxItems)}
	println("start")
	text, err := show(p)
	println(text, err == nil)
	reset()
	both(p)
	bar(2)
	bar(5)
}
