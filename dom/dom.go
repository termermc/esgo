// Package dom has typed versions of what components use most of the APIs of browsers. Requests are in package fetch, and
// URLs in package weburl.
//
// Code that is shared with a server can mention everything here. Functions and methods panic there.
//
// The types are the JavaScript objects themselves, so the rest of an API is available through a conversion, also in
// shared code:
//
//	meta.Value(el).Call("animate", keyframes, 200)
//
// Element has the methods of all kinds of elements. One that the element does not have panics, or returns something
// that is not useful.
package dom

// Rect is where something is in the window, in CSS pixels. Left and Top are negative if it was scrolled out of it.
type Rect struct{ Left, Top, Width, Height float64 }

// ScrollOptions says where ScrollIntoView scrolls to. The zero value has the defaults of browsers.
type ScrollOptions struct {
	// Block is where the element should be vertically. The default is AlignStart.
	Block Align

	// Inline is where the element should be horizontally. The default is AlignNearest.
	Inline Align

	// Behavior says how to get there. The default is what the CSS of the page says.
	Behavior ScrollBehavior
}

// Align is where an element should be after scrolling.
type Align string

const (
	AlignStart  Align = "start"
	AlignCenter Align = "center"
	AlignEnd    Align = "end"

	// AlignNearest scrolls as little as possible, and not at all if the element can be seen.
	AlignNearest Align = "nearest"
)

// ScrollBehavior says how to scroll.
type ScrollBehavior string

const (
	ScrollSmooth  ScrollBehavior = "smooth"
	ScrollInstant ScrollBehavior = "instant"
)

// Sanitizer says what HTML may contain. Browsers also remove everything that could run a script, whatever it says. The
// zero value only leaves text.
type Sanitizer struct {
	// Elements has the names of the elements to keep. Others are removed with everything in them.
	Elements []string

	// Unwrap has the names of elements that are removed, but not what is in them. None can also be in Elements.
	Unwrap []string

	// Attributes has the names of the attributes to keep.
	Attributes []string
}

// TransferFiles is the kind of data that a Transfer has if it has files from outside of the browser.
const TransferFiles = "Files"
