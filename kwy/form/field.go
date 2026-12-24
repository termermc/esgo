package form

import (
	"errors"
	"strconv"
	"strings"

	"pkg.termer.net/kwy"
)

// Field is a field whose value has type T.
type Field[T any] struct {
	*control
	value  T
	checks []func(T) error
	// set is a function because esgo cannot store a Field in an interface if one of
	// its methods copies a T.
	set func(T)
}

// Value returns the value. It is the zero value if the field is empty or not valid.
func (f *Field[T]) Value() T { return f.value }

// Set sets the value that is there before the user changes it.
func (f *Field[T]) Set(v T) {
	f.set(v)
}

// Check adds a rule, which runs on the server and, in an island that uses Watch, in
// the browser. The message of the error is for the user. An empty field is not
// checked.
func (f *Field[T]) Check(rule func(T) error) *Field[T] {
	f.checks = append(f.checks, rule)
	return f
}

// Custom adds a field with its own type. parse decodes a text that is not empty. The
// message of its error is for the user.
func Custom[T any](f *Form, name string, parse func(string) (T, error), format func(T) string, rules ...Rule) *Field[T] {
	return add(f, name, "text", parse, format, rules)
}

func add[T any](f *Form, name, kind string, parse func(string) (T, error), format func(T) string, rules []Rule) *Field[T] {
	id := "field-" + name
	if f.name != "" {
		id = f.name + "-" + name
	}
	c := &control{form: f, id: id, name: name, kind: kind}
	for _, rule := range rules {
		rule(c)
	}
	field := &Field[T]{control: c}
	field.set = func(v T) {
		field.value = v
		c.text = format(v)
		c.initial = c.text
	}
	c.accept = func(text string) error {
		var zero T
		field.value = zero
		if text == "" {
			return nil
		}
		v, err := parse(text)
		if err != nil {
			return err
		}
		for _, rule := range field.checks {
			if err := rule(v); err != nil {
				return err
			}
		}
		field.value = v
		return nil
	}
	f.controls = append(f.controls, c)
	return field
}

func parseText(s string) (string, error) { return s, nil }
func formatText(s string) string         { return s }

// Text adds a field for text. Lines are separated by "\n".
func (f *Form) Text(name string, rules ...Rule) *Field[string] {
	return add(f, name, "text", parseText, formatText, rules)
}

// Password adds a field for a password, which is never sent back to the browser.
func (f *Form) Password(name string, rules ...Rule) *Field[string] {
	return add(f, name, "password", parseText, formatText, append(rules, Secret))
}

var (
	errWhole  = errors.New("Enter a whole number.")
	errNumber = errors.New("Enter a number.")
	errChoice = errors.New("Choose one of the options.")
)

// parseNumber accepts what a browser does, which includes 1e3.
func parseNumber(s string) (float64, error) {
	for i := 0; i < len(s); i++ {
		if !strings.Contains("0123456789+-.eE", s[i:i+1]) {
			return 0, errNumber
		}
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, errNumber
	}
	return n, nil
}

// Int adds a field for a whole number.
func (f *Form) Int(name string, rules ...Rule) *Field[int] {
	return add(f, name, "number", func(s string) (int, error) {
		if n, err := strconv.Atoi(s); err == nil {
			return n, nil
		}
		n, err := parseNumber(s)
		if err != nil || n > 1<<53 || n < -1<<53 || n != float64(int(n)) {
			return 0, errWhole
		}
		return int(n), nil
	}, strconv.Itoa, rules)
}

// Float adds a field for a number.
func (f *Form) Float(name string, rules ...Rule) *Field[float64] {
	return add(f, name, "number", parseNumber, formatNumber, append(rules, anyStep))
}

func anyStep(c *control) { c.attrs = append(c.attrs, kwy.Attr("step", "any")) }

func formatNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// Bool adds a checkbox.
func (f *Form) Bool(name string, rules ...Rule) *Field[bool] {
	return add(f, name, "checkbox", func(string) (bool, error) { return true, nil }, func(v bool) string {
		if v {
			return "on"
		}
		return ""
	}, rules)
}

// Choice is a field that has one of several values.
type Choice[T ~string] struct {
	*Field[T]
	options []T
}

// OneOf adds a field that has one of several values. Other values are not valid.
func OneOf[T ~string](f *Form, name string, options []T, rules ...Rule) *Choice[T] {
	return &Choice[T]{add(f, name, "text", func(s string) (T, error) {
		for _, o := range options {
			if string(o) == s {
				return o, nil
			}
		}
		return "", errChoice
	}, func(v T) string { return string(v) }, rules), options}
}

// Select returns a list to choose from. text returns what the user sees for a value.
// It has an empty option, unless the field is required and has a value at first.
func (c *Choice[T]) Select(text func(T) string, items ...kwy.Item) kwy.Node {
	all := append(c.common(c.id), kwy.Attr("value", c.text))
	if c.initial == "" || !c.required {
		all = append(all, kwy.El("option", kwy.Attr("value", "")))
	}
	for _, o := range c.options {
		all = append(all, kwy.El("option", kwy.Attr("value", string(o)), kwy.Text(text(o))))
	}
	return kwy.El("select", append(all, items...)...)
}

// Radio returns a radio button for one of the values, inside its label.
func (c *Choice[T]) Radio(v T, label string, items ...kwy.Item) kwy.Node {
	all := append(c.common(c.id+"-"+string(v)), kwy.Attr("type", "radio"), kwy.Attr("value", string(v)), kwy.AttrIf("checked", c.text == string(v)))
	return kwy.El("label", kwy.El("input", append(all, items...)...), kwy.Text(label))
}
