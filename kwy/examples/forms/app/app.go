// Package app has pages with forms.
package app

import (
	"fmt"
	"strings"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/forms/islands"
)

func New() *App {
	a := &App{Title: "Forms", Layout: func(c *Context, page Node) Node { return Main(page) }}

	order := func(c *Context) (Node, error) {
		o := islands.NewOrder()
		if o.Submitted(c) {
			if o.Name.Value() == "taken" {
				o.Name.Fail("That name is taken.")
			} else if o.Name.Value() == "broken" {
				o.Fail("Nothing works.")
			} else {
				return P(ID("done"), Text(fmt.Sprintf("%q %q %q %d %g %q %q %q %q %t", o.Name.Value(), o.Email.Value(), o.Note.Value(), o.Count.Value(),
					o.Weight.Value(), o.Size.Value(), o.Color.Value(), o.Code.Value(), o.Password.Value(), o.Agree.Value()))), nil
			}
		}
		return Group(H1(Text("Order")), o.View()), nil
	}
	a.Form("/", order)
	// The same, without App.Form.
	a.Get("/manual", order)
	a.Post("/manual", order)

	var names []string
	a.Get("/live", func(c *Context) (Node, error) {
		return Group(H1(Text("Live")), Frame("/live/form", Named("live"))), nil
	})
	a.Form("/live/form", func(c *Context) (Node, error) {
		f := islands.NewContact()
		if f.Submitted(c) {
			if f.Name.Value() != "Bob" {
				names = append(names, f.Name.Value())
				c.Redirect("/live/form")
				return Node{}, nil
			}
			f.Name.Fail("Bob is here already.")
		}
		return Group(P(ID("names"), Text(strings.Join(names, " "))), Island(islands.Live, islands.LiveProps{Form: f.State()})), nil
	}, Inside("/live"))
	return a
}
