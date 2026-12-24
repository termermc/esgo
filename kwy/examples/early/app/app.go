// Package app is a page with an island that starts late. The tests use it before
// then.
package app

import (
	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/early/islands"
)

func New() *App {
	a := &App{Title: "Early"}
	a.Get("/", func(c *Context) (Node, error) {
		return Group(Div(Attr("style", "height: 300vh")), Island(islands.Survey, islands.SurveyProps{}, WhenVisible)), nil
	})
	return a
}
