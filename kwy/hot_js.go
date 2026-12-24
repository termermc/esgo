//go:build js

package kwy

import (
	"errors"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// These are for changing the code of a page while it runs, and only set during
// development. See build.Develop.
var (
	islandURL func(id string) string // replaces the URL in HTML
	latest    js.Value               // the arguments of Refresh, or undefined
	stale     js.Value
	recreate  func() // creates the App again
	// refreshing is set while everything renders again. Inputs then keep what was typed.
	refreshing bool
	// gotPage gets each new HTML document for the page.
	gotPage func(doc js.Value)
)

// Develop prepares the page for changes to its code. url returns where the code of an
// island is, given its ID. Only package build uses it.
func Develop(url func(id string) string) { islandURL = url }

// Refresh renders everything on the page that runs in the browser again, after
// functions of the program were replaced. newest returns the newest version of a
// function. outdated reports whether a component must start again, given its function
// and the Render that it returned. Other components keep their state. Only package
// build uses it.
func Refresh(newest, outdated js.Value) {
	latest, stale = newest, outdated
	refreshing = true
	for _, is := range islands {
		if is.root != nil && is.alive() {
			is.update()
		}
	}
	// The content of a frame can have other frames.
	for _, f := range frames {
		if f.content != nil && !f.stopped {
			var nodes []Node
			for _, kid := range f.content.kids {
				nodes = append(nodes, kid.node)
			}
			f.place(false).kids(f.content, nodes)
		}
	}
	refreshing = false
	sweep()
	start()
	if recreate == nil || !protect(recreate) {
		return
	}
	for _, f := range frames {
		// The result of a form cannot be loaded again. If a frame is loading, it is about
		// to change anyway.
		if f.content != nil && f.loaded && !f.sent && f.cancel == nil {
			f.refresh = true
			f.loadSoon(f.src)
		}
	}
}

// ServerChanged loads what the server rendered again. Islands and components keep their
// state. head gets the new HTML document of the page, since frames do not include its
// head. Only package build uses it.
func ServerChanged(head func(doc js.Value)) {
	if page == nil || receiving {
		reloadPage()
		return
	}
	go func() {
		if page.sent {
			js.Global().Get("console").Call("info", "This page is the response to a form, so it still shows what the server sent before it changed.")
		} else if page.cancel == nil {
			gotPage = head
			page.refresh = true
			err := page.Load(address())
			gotPage = nil
			if err != nil {
				if !errors.Is(err, errReplaced) {
					logError(err)
				}
				return
			}
		}
		// The page's HTML does not have the content of these.
		for _, f := range frames {
			if !f.top && f.state != "ok" && f.loaded && !f.sent && f.cancel == nil {
				f.refresh = true
				f.loadSoon(f.src)
			}
		}
	}()
}

func newest[F any](f F) F {
	if latest.IsUndefined() {
		return f
	}
	return meta.As[F](latest.Invoke(f))
}

// replaced reports whether m is a component that must start again.
func (m *mounted) replaced() bool {
	return m.in != nil && !stale.IsUndefined() && stale.Invoke(m.in.setup, m.in.render).Bool()
}
