// Command app is a small fullstack program. It renders components on the server,
// and compiles itself to JavaScript for the browser.
//
// Run it with go run ./app, from the examples directory.
package main

import (
	"pkg.termer.net/esgo/examples/components/cart"
	"pkg.termer.net/esgo/examples/components/counter"
	"pkg.termer.net/esgo/examples/components/messages"
	"pkg.termer.net/esgo/examples/components/search"
	"pkg.termer.net/esgo/examples/ui"
)

// Props is everything that the page needs, on the server and in the browser.
type Props struct {
	Cart     cart.Props
	Counter  counter.Props
	Messages messages.Props
	Search   search.Props
}

func section(title string, content ui.Node) ui.Node {
	return ui.El("section", ui.El("h2", ui.Text(title)), content)
}

// Page is the content of the page.
func Page(h *ui.Handle[Props]) ui.Render {
	return func() ui.Node {
		p := h.Props()
		return ui.El("main",
			ui.El("h1", ui.Text("esgo")),
			section("Counter", ui.Component(counter.Counter, p.Counter)),
			section("Search", ui.Component(search.Search, p.Search)),
			section("Cart", ui.Component(cart.Cart, p.Cart)),
			section("Messages", ui.Component(messages.Messages, p.Messages)),
		)
	}
}
