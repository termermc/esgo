// Package islands has forms, and a component that shows one while it is filled in.
package islands

import (
	"errors"
	"strings"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/form"
)

type Size string

var sizes = []Size{"small", "large"}

func (s Size) Text() string { return strings.ToUpper(string(s[:1])) + string(s[1:]) }

// Order has a field of each kind.
type Order struct {
	*form.Form
	Name     *form.Field[string]
	Email    *form.Field[string]
	Note     *form.Field[string]
	Count    *form.Field[int]
	Weight   *form.Field[float64]
	Size     *form.Choice[Size]
	Color    *form.Choice[Size]
	Code     *form.Field[[]string]
	Password *form.Field[string]
	Agree    *form.Field[bool]
}

func NewOrder() *Order {
	f := form.New("order")
	o := &Order{
		Form:     f,
		Name:     f.Text("name", form.Required, form.MaxLength(10)),
		Email:    f.Text("email", form.Message(form.Email, "That is no address.")),
		Note:     f.Text("note", form.MinLength(3)),
		Count:    f.Int("count", form.Required, form.Min(1), form.Max(5)),
		Weight:   f.Float("weight", form.Min(0.5)),
		Size:     f.OneOf("size", sizes, form.Required),
		Color:    f.OneOf("color", sizes),
		Code:     f.Custom("code", parseCode, func(s []string) string { return strings.Join(s, "-") }),
		Password: f.Password("password"),
		Agree:    f.Bool("agree", form.Required),
	}
	o.Count.Set(2)
	o.Name.Check(func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("A name needs a letter.")
		}
		return nil
	})
	return o
}

func parseCode(s string) ([]string, error) {
	parts := strings.Split(s, "-")
	if len(parts) != 2 {
		return nil, errors.New("A code looks like a-b.")
	}
	return parts, nil
}

func row(label string, f form.Any) Node { return Div(f.Label(label), f.Input(), f.Problem()) }

func (o *Order) View() Node {
	return o.Render(
		row("Name", o.Name),
		row("Email", o.Email),
		Div(o.Note.Label("Note"), o.Note.Textarea(), o.Note.Problem()),
		row("Count", o.Count),
		row("Weight", o.Weight),
		Div(o.Size.Label("Size"), o.Size.Select(Size.Text), o.Size.Problem()),
		Div(o.Color.Radio("small", "S"), o.Color.Radio("large", "L"), o.Color.Problem()),
		row("Code", o.Code),
		row("Password", o.Password),
		row("Agree", o.Agree),
		o.Problem(),
		Unsent(Text("Not sent.")),
		Button(Text("Order")))
}

// Contact is a small form for an island.
type Contact struct {
	*form.Form
	Name *form.Field[string]
	Age  *form.Field[int]
	Met  *form.Field[form.Date]
	News *form.Field[bool]
}

func NewContact() *Contact {
	f := form.New()
	c := &Contact{f, f.Text("name", form.Required, form.MaxLength(10)), f.Int("age", form.Min(18)), f.Date("met", form.MinDate(form.Date{Year: 2000, Month: 1, Day: 1})), f.Bool("news")}
	c.Met.Check(func(d form.Date) error {
		if d.Month == 2 && d.Day == 29 {
			return errors.New("Not on " + d.String() + ".")
		}
		return nil
	})
	c.Name.Check(func(s string) error {
		if strings.Contains(s, "x") {
			return errors.New("No x, please.")
		}
		return nil
	})
	return c
}

type LiveProps struct {
	Form form.State `json:"form"`
}

func Live(h *Handle[LiveProps]) Render {
	f := NewContact()
	f.Watch(h)
	f.SendTo("/live/form")
	return func() Node {
		f.Restore(h.Props().Form)
		return f.Render(Target("live"),
			row("Name", f.Name),
			row("Age", f.Age),
			row("Met", f.Met),
			row("News", f.News),
			f.Problem(),
			Unsent(Text("Not sent.")),
			If(f.Sending(), P(ID("sending"), Text("Adding "+f.Name.Value()+"…"))),
			Button(Text("Add")))
	}
}
