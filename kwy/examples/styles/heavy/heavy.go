// Package heavy is a part of an app that loads when it is needed.
//
//js:dynamic
package heavy

import (
	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
)

var chart = css.New("heavy").Class("chart", "color: rgb(25, 26, 27)")

func Chart() Node { return P(Class(chart), Text("Chart")) }
