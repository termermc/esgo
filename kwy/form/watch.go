package form

import (
	"context"

	"pkg.termer.net/esgo/meta"
	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/dom"
)

// watch connects a form to the island that shows it.
type watch struct {
	form     *Form
	update   func()
	sending  bool
	restored bool
	state    string // the ID of the last State
}

// Watch makes a form in an island show problems in the page as soon as the user
// leaves a field, instead of the browser's own popups. Call it when the component
// starts, with the Update method of its Handle.
func (f *Form) Watch(update func() meta.Promise[struct{}]) {
	w := &watch{form: f, update: func() { update() }}
	f.watch = w
	for _, c := range f.controls {
		c.watchItems = w.items(c)
	}
}

// Sending reports whether a form that uses Watch is being sent. Its values are what
// was sent, so an island can show the result before the server has responded.
func (f *Form) Sending() bool { return f.watch != nil && f.watch.sending }

func (w *watch) formItems() []kwy.Item {
	done := func(ctx context.Context, e dom.Event) {
		w.sending = false
		w.update()
	}
	return []kwy.Item{
		kwy.On("submit", func(ctx context.Context, e dom.Event) {
			w.sending = true
			w.update()
		}),
		kwy.On("sent", done),
		kwy.On("unsent", done),
		kwy.On("reset", func(ctx context.Context, e dom.Event) {
			w.form.problem = ""
			for _, c := range w.form.controls {
				c.text, c.problem = c.initial, ""
				c.accept(c.text)
			}
			w.update()
		}),
	}
}

func (w *watch) items(c *control) func() []kwy.Item {
	var el dom.Element
	// The browser must always know what Check says, because it decides whether the
	// form is sent.
	check := func() {
		problem := ""
		if err := c.accept(c.text); err != nil {
			problem = err.Error()
		}
		el.SetCustomValidity(problem)
	}
	changed := func(e dom.Event) {
		el = e.Target()
		if c.kind != "checkbox" {
			c.text = el.Value()
		} else if el.Checked() {
			c.text = "on"
		} else {
			c.text = ""
		}
		check()
	}
	return func() []kwy.Item {
		return []kwy.Item{
			kwy.Ref(func(e dom.Element) {
				el = e
				check()
			}),
			kwy.On("input", func(ctx context.Context, e dom.Event) {
				changed(e)
				if c.problem != "" { // tell once it is solved
					c.problem = el.ValidationMessage()
				}
				w.update()
			}),
			kwy.On("change", func(ctx context.Context, e dom.Event) {
				changed(e)
				c.problem = el.ValidationMessage()
				w.update()
			}),
			// The user tried to send the form.
			kwy.On("invalid", func(ctx context.Context, e dom.Event) {
				e.PreventDefault() // no popup
				c.problem = e.Target().ValidationMessage()
				if w.form.firstInvalid(c) {
					e.Target().Focus()
				}
				w.update()
			}),
		}
	}
}

// State is what a server knows about a form, for the props of an island.
type State struct {
	ID      string       `json:"id,omitempty"` // differs each time the form was sent
	Problem string       `json:"problem,omitempty"`
	Fields  []FieldState `json:"fields,omitempty"`
}

type FieldState struct {
	Name    string `json:"name"`
	Text    string `json:"text,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// State returns the values and problems of the form, without secrets.
func (f *Form) State() State {
	s := State{Problem: f.problem}
	if f.sent {
		s.ID = newID()
	}
	for _, c := range f.controls {
		field := FieldState{Name: c.name, Problem: c.problem}
		if !c.secret {
			field.Text = c.text
		}
		if field.Text != "" || field.Problem != "" {
			s.Fields = append(s.Fields, field)
		}
	}
	return s
}

// Restore gives the form in an island the State from its props. Call it each time the
// island renders; it only does something if the server sent a new state.
func (f *Form) Restore(s State) {
	w := f.watch
	if w == nil {
		panic("form: Restore needs Watch")
	}
	if w.restored && s.ID == w.state {
		return
	}
	first := !w.restored
	w.restored = true
	w.state = s.ID
	f.problem = s.Problem
	for _, c := range f.controls {
		c.problem = ""
		for _, field := range s.Fields {
			if field.Name != c.name {
				continue
			}
			c.problem = field.Problem
			if first { // later, the user may have changed it
				c.text = field.Text
				c.accept(c.text)
				if s.ID == "" {
					c.initial = c.text
				}
			}
		}
	}
}
