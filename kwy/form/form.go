// Package form has typed forms. One definition renders a form, decodes what was
// sent, and checks it, on a server and in a browser.
//
//	type Review struct {
//		*form.Form
//		Text   *form.Field[string]
//		Rating *form.Field[int]
//	}
//
//	func NewReview() *Review {
//		f := form.New()
//		return &Review{f, f.Text("text", form.Required, form.MaxLength(500)), f.Int("rating", form.Min(1), form.Max(5))}
//	}
package form

import (
	"net/http"
	"slices"

	"pkg.termer.net/kwy"
)

// nameControl is the hidden control that tells which form was sent.
const nameControl = "_form"

// Form is a form without its fields. Embed it in a struct that has them.
type Form struct {
	name     string
	controls []*control
	problem  string
	action   string
	c        *kwy.Context // from Submitted
	sent     bool

	watch *watch
}

// New returns a form without fields. Forms that are on the same page, or that have
// the same action, need different names.
func New(name ...string) *Form {
	f := &Form{}
	if len(name) > 0 {
		f.name = name[0]
	}
	return f
}

// Submitted reports whether this form was sent, and is valid. If it was sent but is
// not valid, it has the problems and what was typed, so an action can show it again.
// The status of the response is then 422.
func (f *Form) Submitted(c *kwy.Context) bool {
	f.c = c
	if c.Method != http.MethodPost || c.Form(nameControl) != f.name {
		return false
	}
	f.sent = true
	valid := true
	for _, ctl := range f.controls {
		ctl.read(c.Form(ctl.name))
		valid = valid && ctl.problem == ""
	}
	if !valid {
		c.Status = http.StatusUnprocessableEntity
	}
	return valid
}

// Fail adds a problem that is not about one field, such as a wrong password.
func (f *Form) Fail(problem string) {
	f.problem = problem
	f.failed()
}

func (f *Form) failed() {
	if f.sent {
		f.c.Status = http.StatusUnprocessableEntity
	}
}

// SendTo sets the URL that handles the form. It is only needed if that is not the
// action that called Submitted.
func (f *Form) SendTo(url string) { f.action = url }

// Render returns the form element. Items are its content and attributes.
func (f *Form) Render(items ...kwy.Item) kwy.Node {
	all := []kwy.Item{kwy.Attr("method", "post")}
	action := f.action
	if action == "" && f.c != nil {
		action = f.c.URL()
		if f.c.Framed {
			all = append(all, kwy.Target(""))
		}
	}
	if action != "" {
		all = append(all, kwy.Attr("action", action))
	}
	if f.name != "" {
		all = append(all, kwy.El("input", kwy.Attr("type", "hidden"), kwy.Attr("name", nameControl), kwy.Attr("value", f.name)))
	}
	if f.watch != nil {
		all = append(all, f.watch.formItems()...)
	}
	return kwy.El("form", append(all, items...)...)
}

// Problem returns an element with the problem from Fail, or nothing.
func (f *Form) Problem(items ...kwy.Item) kwy.Node {
	if f.problem == "" {
		return kwy.Node{}
	}
	return kwy.El("p", append([]kwy.Item{kwy.Attr("role", "alert"), kwy.Text(f.problem)}, items...)...)
}

// firstInvalid reports whether c is the first field with a problem.
func (f *Form) firstInvalid(c *control) bool {
	i := slices.IndexFunc(f.controls, func(c *control) bool { return c.problem != "" })
	return i >= 0 && f.controls[i] == c
}

// Any is a field of any type, for components that show all kinds of them.
type Any interface {
	Label(text string, items ...kwy.Item) kwy.Node
	Input(items ...kwy.Item) kwy.Node
	Problem(items ...kwy.Item) kwy.Node
	Invalid() bool
}

// control is the part of a field that does not depend on its type.
type control struct {
	form       *Form
	id, name   string
	kind       string // the type of the input
	attrs      []kwy.Item
	checks     []check
	required   bool
	secret     bool
	text       string // what was typed, or "on" for a checkbox
	initial    string
	problem    string
	accept     func(text string) error // decodes the text
	watchItems func() []kwy.Item
}

// check returns what is wrong with a text, or an empty string.
type check func(text string) string

func (c *control) read(text string) {
	c.text = normal(text)
	c.problem = ""
	for _, f := range c.checks {
		if c.problem = f(c.text); c.problem != "" {
			return
		}
	}
	if err := c.accept(c.text); err != nil {
		c.problem = err.Error()
	}
}

// Invalid reports whether the field has a problem.
func (c *control) Invalid() bool { return c.problem != "" }

// Empty reports whether nothing was typed or chosen. It tells an optional number
// that is missing from 0.
func (c *control) Empty() bool { return c.text == "" }

// Fail adds a problem that only the action can find, such as a name that is taken.
func (c *control) Fail(problem string) {
	c.problem = problem
	c.form.failed()
}

// Label returns a label for the field's input.
func (c *control) Label(text string, items ...kwy.Item) kwy.Node {
	return kwy.El("label", append([]kwy.Item{kwy.Attr("for", c.id), kwy.Text(text)}, items...)...)
}

// Problem returns an element that says what is wrong with the field, or nothing.
func (c *control) Problem(items ...kwy.Item) kwy.Node {
	if c.problem == "" {
		return kwy.Node{}
	}
	return kwy.El("p", append([]kwy.Item{kwy.ID(c.id + "-problem"), kwy.Text(c.problem)}, items...)...)
}

// Input returns the field's input element.
func (c *control) Input(items ...kwy.Item) kwy.Node {
	all := append(c.common(c.id), kwy.Attr("type", c.kind))
	if c.kind == "checkbox" {
		all = append(all, kwy.AttrIf("checked", c.text != ""))
	} else if !c.secret {
		all = append(all, kwy.Attr("value", c.text))
	}
	return kwy.El("input", append(all, items...)...)
}

// Textarea returns an input for several lines of text.
func (c *control) Textarea(items ...kwy.Item) kwy.Node {
	return kwy.El("textarea", append(append(c.common(c.id), kwy.Attr("value", c.text)), items...)...)
}

// common returns what all elements for a field have.
func (c *control) common(id string) []kwy.Item {
	all := append([]kwy.Item{kwy.ID(id), kwy.Attr("name", c.name)}, c.attrs...)
	if c.problem != "" {
		all = append(all, kwy.Attr("aria-invalid", "true"), kwy.Attr("aria-describedby", c.id+"-problem"))
		if c.form.sent && c.form.firstInvalid(c) {
			all = append(all, kwy.Attr("autofocus", ""))
		}
	}
	if c.watchItems != nil {
		all = append(all, c.watchItems()...)
	}
	return all
}
