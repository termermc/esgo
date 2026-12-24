package form_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/form"
)

func handler(t *testing.T, a *App) http.Handler {
	t.Helper()
	assets, err := LoadAssets(fstest.MapFS{}, []byte(`{"path": "/js/", "runtime": {"file": "run.js"}}`))
	if err != nil {
		t.Fatal(err)
	}
	return a.Handler(Options{Assets: assets, Development: true})
}

func send(h http.Handler, path string, values url.Values, framed bool) (int, string, http.Header) {
	r := httptest.NewRequest("GET", path, nil)
	if values != nil {
		r = httptest.NewRequest("POST", path, strings.NewReader(values.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if framed {
		r.Header.Set("X-Partial", "frame")
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code, w.Body.String(), w.Header()
}

func TestRules(t *testing.T) {
	type size string
	long := strings.Repeat("x", 6)
	for _, test := range []struct {
		name string
		add  func(f *form.Form) form.Any
		ok   []string
		bad  map[string]string
	}{
		{"optional", func(f *form.Form) form.Any { return f.Int("x", form.Min(1)) }, []string{"", "1"}, map[string]string{"0": "Enter 1 or more."}},
		{"required", func(f *form.Form) form.Any { return f.Text("x", form.Required) }, []string{" ", "a"}, map[string]string{"": "Fill in this field."}},
		{"int", func(f *form.Form) form.Any { return f.Int("x") }, []string{"-3", "1e3", "5.0", "007"},
			map[string]string{"a": "Enter a whole number.", "1.5": "Enter a whole number.", "NaN": "Enter a whole number.", "0x10": "Enter a whole number.", "1e300": "Enter a whole number.", "1_0": "Enter a whole number."}},
		{"float", func(f *form.Form) form.Any { return f.Float("x", form.Max(2.5)) }, []string{"2.5", "-1e3"}, map[string]string{"2.6": "Enter 2.5 or less.", "inf": "Enter a number."}},
		{"length", func(f *form.Form) form.Any { return f.Text("x", form.MinLength(2), form.MaxLength(5)) }, []string{"", "ab", "éèêëā", "😀", "a\r\nb\r\nc"},
			map[string]string{"a": "Use at least 2 characters.", long: "Use at most 5 characters.", "😀😀😀": "Use at most 5 characters."}},
		{"email", func(f *form.Form) form.Any { return f.Text("x", form.Email) }, []string{"a@b", "a.b+c@d.example"}, map[string]string{"a": "Enter an email address.", "a@b c": "Enter an email address."}},
		{"url", func(f *form.Form) form.Any { return f.Text("x", form.URL) }, []string{"https://a.b/c", "tel:1"}, map[string]string{"a.b": "Enter a complete URL.", "https://a b": "Enter a complete URL.", "https://": "Enter a complete URL."}},
		{"pattern", func(f *form.Form) form.Any { return f.Text("x", form.Pattern("a|b", "Type a or b.")) }, []string{"a", "b"}, map[string]string{"ab": "Type a or b."}},
		{"message", func(f *form.Form) form.Any {
			return f.Text("x", form.Message(form.Required, "Who?"), form.MaxLength(1))
		}, []string{"a"}, map[string]string{"": "Who?", "ab": "Use at most 1 characters."}},
		{"choice", func(f *form.Form) form.Any { return f.OneOf("x", []size{"s", "l"}) }, []string{"", "s"}, map[string]string{"xl": "Choose one of the options."}},
		{"date", func(f *form.Form) form.Any {
			return f.Date("x", form.MinDate(form.Date{Year: 1900, Month: 1, Day: 31}), form.MaxDate(form.Date{Year: 2024, Month: 2, Day: 29}))
		}, []string{"", "1900-01-31", "2024-02-29", "2000-02-29", "1999-12-31"},
			map[string]string{"1900-01-30": "Enter 1900-01-31 or later.", "0999-01-01": "Enter 1900-01-31 or later.", "2024-03-01": "Enter 2024-02-29 or earlier.",
				"12024-01-01": "Enter 2024-02-29 or earlier.", "2023-02-29": "Enter a date.", "1900-02-29": "Enter a date.", "2020-04-31": "Enter a date.", "2020-13-01": "Enter a date.",
				"2020-00-01": "Enter a date.", "2020-01-00": "Enter a date.", "0000-01-01": "Enter a date.", "20-01-01": "Enter a date.", "2020-1-01x": "Enter a date.", "+020-01-01": "Enter a date.", "01/02/2020": "Enter a date."}},
		{"checkbox", func(f *form.Form) form.Any { return f.Bool("x", form.Required) }, []string{"on"}, map[string]string{"": "Fill in this field."}},
		{"check", func(f *form.Form) form.Any {
			return f.Text("x").Check(func(s string) error { return errors.New("no " + s) })
		}, []string{""}, map[string]string{"a": "no a"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			try := func(text string) (valid bool, problem string) {
				a := &App{}
				a.Post("/", func(c *Context) (Node, error) {
					f := form.New()
					field := test.add(f)
					valid = f.Submitted(c)
					if valid == field.Invalid() || valid != (c.Status == 200) {
						t.Errorf("%q: valid %t, status %d", text, valid, c.Status)
					}
					return field.Problem(), nil
				})
				_, page, _ := send(handler(t, a), "/", url.Values{"x": {text}}, true)
				return valid, page
			}
			for _, text := range test.ok {
				if valid, problem := try(text); !valid {
					t.Errorf("%q: %s", text, problem)
				}
			}
			for text, want := range test.bad {
				if valid, problem := try(text); valid || problem != `<p id="field-x-problem">`+want+`</p>` {
					t.Errorf("%q: %s", text, problem)
				}
			}
		})
	}
}

func TestDate(t *testing.T) {
	f := form.New()
	limit := form.DateOf(time.Date(2013, 5, 7, 23, 0, 0, 0, time.FixedZone("", 3600)))
	birthday := f.Date("birthday", form.Required, form.MaxDate(limit))
	html := func() string {
		a := &App{}
		a.Get("/", func(c *Context) (Node, error) { return birthday.Input(), nil })
		_, page, _ := send(handler(t, a), "/", nil, true)
		return page
	}
	if got, want := html(), `<input id="field-birthday" name="birthday" required="" max="2013-05-07" type="date" value="">`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	birthday.Set(form.Date{Year: 987, Month: 6, Day: 5})
	if got := html(); !strings.Contains(got, `value="0987-06-05"`) || birthday.Value().Day != 5 {
		t.Errorf("after Set: %s", got)
	}
	birthday.Set(form.Date{})
	if got := html(); !strings.Contains(got, `value=""`) || !birthday.Empty() {
		t.Errorf("after setting no date: %s", got)
	}
}

func TestShowAgain(t *testing.T) {
	a := &App{}
	action := func(c *Context) (Node, error) {
		f := form.New("in")
		name, password, n := f.Text("name", form.Required), f.Password("password"), f.Int("n")
		n.Set(7)
		other := form.New("other")
		if other.Submitted(c) {
			t.Error("the other form was not sent")
		}
		if f.Submitted(c) {
			if name.Value() != "a\nb" || n.Value() != 0 || !n.Empty() {
				t.Errorf("values: %q %d", name.Value(), n.Value())
			}
			password.Fail("Wrong <password>.")
			f.Fail("Try again.")
		}
		return f.Render(name.Textarea(), password.Input(), password.Problem(), n.Input(), f.Problem()), nil
	}
	a.Form("/x", action)
	a.Get("/manual", action)
	a.Post("/manual", action)
	h := handler(t, a)
	for _, framed := range []bool{false, true} {
		values := url.Values{"_form": {"in"}, "name": {"a\r\nb"}, "password": {"hunter2"}, "n": {""}}
		status, page, _ := send(h, "/x?q=1", values, framed)
		for _, want := range []string{
			`action="/x?q=1"`, `<input type="hidden" name="_form" value="in">`, "name=\"name\" required=\"\">\na\nb</textarea>",
			`<input id="in-password" name="password" aria-invalid="true" aria-describedby="in-password-problem" autofocus="" type="password">`,
			`<p id="in-password-problem">Wrong &lt;password&gt;.</p>`, `type="number" value=""`, `<p role="alert">Try again.</p>`,
		} {
			if !strings.Contains(page, want) {
				t.Errorf("missing %s in %s", want, page)
			}
		}
		if status != 422 || strings.Contains(page, "hunter2") || strings.Contains(page, "data-frame-target") != framed {
			t.Errorf("%d %s", status, page)
		}
		// Get and Post do the same as Form.
		for _, v := range []url.Values{nil, values} {
			s1, p1, _ := send(h, "/x", v, framed)
			s2, p2, _ := send(h, "/manual", v, framed)
			if s1 != s2 || p1 != strings.ReplaceAll(p2, "/manual", "/x") {
				t.Errorf("Form:\n%s\nGet and Post:\n%s", p1, p2)
			}
		}
	}
	if status, page, _ := send(h, "/x", nil, false); status != 200 || !strings.Contains(page, `value="7"`) || strings.Contains(page, "aria-invalid") {
		t.Errorf("%d %s", status, page)
	}
}

func TestState(t *testing.T) {
	a := &App{}
	var states []form.State
	a.Form("/", func(c *Context) (Node, error) {
		f := form.New()
		f.Text("a", form.Required)
		f.Password("p")
		f.Submitted(c)
		states = append(states, f.State())
		return Node{}, nil
	})
	h := handler(t, a)
	send(h, "/", nil, false)
	for range 2 {
		send(h, "/", url.Values{"p": {"hunter2"}}, false)
	}
	if states[0].ID != "" || states[1].ID == "" || states[1].ID == states[2].ID || len(states[1].Fields) != 1 || states[1].Fields[0] != (form.FieldState{Name: "a", Problem: "Fill in this field."}) {
		t.Errorf("%+v", states)
	}
}

func TestInside(t *testing.T) {
	a := &App{OnError: func(error) {}, Layout: func(c *Context, page Node) Node { return Main(page) }}
	a.Get("/albums/{id}", func(c *Context) (Node, error) {
		if c.Param("id") == "none" {
			return Text("no frame"), nil
		}
		c.Title = "Album " + c.Param("id")
		return Group(H1(Text(c.Param("id"))), Frame("/albums/"+url.PathEscape(c.Param("id"))+"/reviews", Lazy, Fallback(Text("…")))), nil
	})
	a.Form("/albums/{id}/reviews", func(c *Context) (Node, error) {
		f := form.New()
		text := f.Text("text", form.Required)
		if f.Submitted(c) {
			c.Redirect(c.Path)
			return Node{}, nil
		}
		return Group(Text("page "+c.Query("page")), f.Render(text.Input(), text.Problem())), nil
	}, Inside("/albums/{id}"))
	h := handler(t, a)

	status, page, _ := send(h, "/albums/a%20b/reviews?page=2", nil, false)
	for _, want := range []string{"<title>Album a b</title>", "<main><!--[c--><h1>a b</h1><!--[f ok 2  /albums/a%2520b/reviews%3Fpage%3D2-->page 2<form"} {
		if status != 200 || !strings.Contains(page, want) {
			t.Errorf("missing %s in %d %s", want, status, page)
		}
	}
	status, page, _ = send(h, "/albums/x/reviews", url.Values{"text": {""}}, false)
	if status != 422 || !strings.Contains(page, "<h1>x</h1>") || !strings.Contains(page, "Fill in this field.") {
		t.Errorf("%d %s", status, page)
	}
	status, _, header := send(h, "/albums/x/reviews", url.Values{"text": {"a"}}, false)
	if status != 303 || header.Get("Location") != "/albums/x/reviews" {
		t.Errorf("%d %v", status, header)
	}
	if _, page, _ = send(h, "/albums/x/reviews", nil, true); strings.Contains(page, "<h1>") {
		t.Errorf("frame: %s", page)
	}
	if status, page, _ = send(h, "/albums/none/reviews", nil, false); status != 500 || !strings.Contains(page, "has no frame") {
		t.Errorf("%d %s", status, page)
	}
	defer func() {
		if recover() == nil {
			t.Error("a page needs a parameter that the frame does not have")
		}
	}()
	a.Get("/x", nil, Inside("/{y}"))
}
