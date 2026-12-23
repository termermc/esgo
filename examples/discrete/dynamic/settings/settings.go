// Package settings is only loaded when it is needed.
//
//js:dynamic
package settings

import "pkg.termer.net/esgo/examples/discrete/dynamic/charts"

// MaxItems and Props can be used without loading the package, since neither needs
// any of its code.
const MaxItems = 3

type Props struct {
	Title string
	Items []int
}

func Show(p Props) string { return p.Title + ": " + charts.Bar(len(p.Items)) }

func Reset() { println("reset") }
