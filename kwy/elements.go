package kwy

import (
	"errors"
	"strings"
)

// Group returns nodes without an element around them.
//
//js:readonly
func Group(kids ...Node) Node { return Node{kids: kids} }

// Text returns text. It is never treated as HTML.
//
//js:readonly
func Text(s string) Node { return Node{tag: textTag, text: s} }

// UnsafeHTML returns HTML that is used as it is, such as the output of a Markdown
// renderer. Kwy does not check it, so it must never contain what a user wrote, unless
// that was escaped or sanitized. This includes URLs that run scripts.
//
// All elements in it must be closed, or the page around it breaks. Style sheets of
// package css only load for classes outside of it. Scripts in it only run if they are in
// the HTML of a page that loads fully.
//
//js:readonly
func UnsafeHTML(html string) Node { return Node{tag: htmlTag, text: html} }

var errMarks = errors.New("unsafe HTML must not contain comments that start with [ or ], so it was left out")

// hasMarks reports whether HTML has comments that could be mistaken for those that mark
// the parts of a page.
func hasMarks(html string) bool {
	return strings.Contains(html, "<!--[") || strings.Contains(html, "<!--]")
}

// Attr returns an attribute.
//
//js:readonly
func Attr(name, value string) Item { return attr{name, value} }

// AttrIf returns an attribute without a value, such as disabled, if cond is true.
//
//js:readonly
func AttrIf(name string, cond bool) Item {
	if cond {
		return attr{name, ""}
	}
	return noItem{}
}

// Class returns the class attribute. It leaves out empty names. Package css creates
// classes with styles.
//
//js:readonly
func Class(names ...string) Item {
	all := ""
	for _, name := range names {
		if all != "" && name != "" {
			all += " "
		}
		all += name
	}
	return attr{"class", all}
}

//js:readonly
func ID(id string) Item { return attr{"id", id} }

//js:readonly
func Href(url string) Item { return attr{"href", url} }

// El returns an element.
//
//js:readonly
func El(tag string, items ...Item) Node {
	n := Node{tag: tag}
	for _, item := range items {
		item.add(&n)
	}
	return n
}

//js:readonly
func A(items ...Item) Node { return El("a", items...) }

//js:readonly
func Article(items ...Item) Node { return El("article", items...) }

//js:readonly
func Aside(items ...Item) Node { return El("aside", items...) }

//js:readonly
func Button(items ...Item) Node { return El("button", items...) }

//js:readonly
func Code(items ...Item) Node { return El("code", items...) }

//js:readonly
func Details(items ...Item) Node { return El("details", items...) }

//js:readonly
func Div(items ...Item) Node { return El("div", items...) }

//js:readonly
func Em(items ...Item) Node { return El("em", items...) }

//js:readonly
func Fieldset(items ...Item) Node { return El("fieldset", items...) }

//js:readonly
func Figure(items ...Item) Node { return El("figure", items...) }

//js:readonly
func Footer(items ...Item) Node { return El("footer", items...) }

//js:readonly
func Form(items ...Item) Node { return El("form", items...) }

//js:readonly
func H1(items ...Item) Node { return El("h1", items...) }

//js:readonly
func H2(items ...Item) Node { return El("h2", items...) }

//js:readonly
func H3(items ...Item) Node { return El("h3", items...) }

//js:readonly
func Header(items ...Item) Node { return El("header", items...) }

//js:readonly
func Img(items ...Item) Node { return El("img", items...) }

//js:readonly
func Input(items ...Item) Node { return El("input", items...) }

//js:readonly
func Label(items ...Item) Node { return El("label", items...) }

//js:readonly
func Li(items ...Item) Node { return El("li", items...) }

//js:readonly
func Main(items ...Item) Node { return El("main", items...) }

//js:readonly
func Nav(items ...Item) Node { return El("nav", items...) }

//js:readonly
func Ol(items ...Item) Node { return El("ol", items...) }

//js:readonly
func Option(items ...Item) Node { return El("option", items...) }

//js:readonly
func P(items ...Item) Node { return El("p", items...) }

//js:readonly
func Pre(items ...Item) Node { return El("pre", items...) }

//js:readonly
func Section(items ...Item) Node { return El("section", items...) }

//js:readonly
func Select(items ...Item) Node { return El("select", items...) }

//js:readonly
func Small(items ...Item) Node { return El("small", items...) }

//js:readonly
func Span(items ...Item) Node { return El("span", items...) }

//js:readonly
func Strong(items ...Item) Node { return El("strong", items...) }

//js:readonly
func Summary(items ...Item) Node { return El("summary", items...) }

//js:readonly
func Table(items ...Item) Node { return El("table", items...) }

//js:readonly
func Tbody(items ...Item) Node { return El("tbody", items...) }

//js:readonly
func Td(items ...Item) Node { return El("td", items...) }

//js:readonly
func Textarea(items ...Item) Node { return El("textarea", items...) }

//js:readonly
func Th(items ...Item) Node { return El("th", items...) }

//js:readonly
func Thead(items ...Item) Node { return El("thead", items...) }

//js:readonly
func Tr(items ...Item) Node { return El("tr", items...) }

//js:readonly
func Ul(items ...Item) Node { return El("ul", items...) }
