// Package app is a small shop. All of it renders on the server or while building
// static files, except for the islands.
package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/examples/shop/islands"
	"pkg.termer.net/kwy/form"
)

type album struct{ id, title, about string }

var albums = []album{
	{"blue", "Blue", "Ten songs about travel."},
	{"kind", "Kind", "It sold <many> copies & more."},
	{"low", "Low", "Half of it has no words."},
}

// Shop holds the data.
type Shop struct {
	// Delay is how long recommendations take.
	Delay func()

	mu      sync.Mutex
	reviews map[string][]string
	loads   int
}

// Open returns a shop without reviews.
func Open() (*Shop, error) {
	return &Shop{reviews: map[string][]string{}, Delay: func() { time.Sleep(time.Second) }}, nil
}

// App returns the pages.
func (s *Shop) App() *App {
	a := &App{Title: "Shop", Lang: "en", Layout: layout}
	a.Get("/", s.home)
	a.Get("/albums/{id}", s.album)
	a.Get("/albums/{id}/recommended", s.recommended)
	a.Form("/albums/{id}/reviews", s.reviewList, Inside("/albums/{id}"))
	a.Get("/time", s.time)
	return a
}

// Handler adds an API to the pages.
func (s *Shop) Handler(pages http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", pages)
	mux.HandleFunc("GET /api/albums", func(w http.ResponseWriter, r *http.Request) {
		names := []string{}
		for _, a := range albums {
			names = append(names, a.title)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(names)
	})
	return mux
}

var _ = css.Raw(`
:root { --accent: teal }
body {
	font: 16px/1.5 system-ui;
	max-width: 40rem;
	margin: 2rem auto;
	padding: 0 1rem;
}
`)

var tall = css.Class("tall", "height: 150vh")

// Only the pages of albums use these.
var (
	albumStyles = css.New("album")

	about = albumStyles.Class("about", `
		padding-left: 1rem;
		border-left: 3px solid var(--accent);
	`)
	loads = albumStyles.Class("loads", "color: gray")
)

func layout(c *Context, page Node) Node {
	return Group(
		Header(
			Nav(A(Href("/"), Text("Shop"))),
			Island(islands.Counter, islands.CounterProps{Label: "Likes", Initial: 1})),
		Main(page),
		Footer(Text("You are at "+c.Path)))
}

func (s *Shop) home(c *Context) (Node, error) {
	return Group(
		H1(Text("Albums")),
		Ul(Map(albums, func(a album) Node {
			return Li(Key(a.id), A(Href("/albums/"+a.id), Text(a.title)))
		})),
		Div(Class(tall)),
		Island(islands.Counter, islands.CounterProps{Label: "At the bottom"}, WhenVisible, Key("bottom")),
		Frame("/time", Lazy, Fallback(P(Text("Loading the time…"))))), nil
}

func find(c *Context) (album, bool) {
	i := slices.IndexFunc(albums, func(a album) bool { return a.id == c.Param("id") })
	if i < 0 {
		c.Status = http.StatusNotFound
		return album{}, false
	}
	return albums[i], true
}

func (s *Shop) album(c *Context) (Node, error) {
	a, ok := find(c)
	if !ok {
		return H1(Text("No such album")), nil
	}
	c.Title = a.title + " – Shop"
	return Group(
		H1(Text(a.title)),
		Island(islands.Disclosure, islands.DisclosureProps{Title: "About"},
			P(Class(about), Text(a.about)),
			Island(islands.Counter, islands.CounterProps{Label: "Useful"})),
		Frame("/albums/"+a.id+"/reviews", Named("reviews")),
		Frame("/albums/"+a.id+"/recommended", Named("recommended"), Fallback(P(Text("Loading recommendations…")))),
		Island(islands.Reload, islands.ReloadProps{Frame: "recommended"})), nil
}

func (s *Shop) recommended(c *Context) (Node, error) {
	s.Delay()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loads++
	return Section(ID("recommended"),
		H2(Text("Recommended")),
		P(Class(loads), Text("Loaded "+strconv.Itoa(s.loads)+" times")),
		Island(islands.Counter, islands.CounterProps{Label: "Agree"}),
		Ul(Map(albums, func(a album) Node {
			return If(a.id != c.Param("id"), Li(Key(a.id), A(Href("/albums/"+a.id), Text(a.title))))
		}))), nil
}

type review struct {
	*form.Form
	Text *form.Field[string]
}

func newReview() *review {
	f := form.New()
	r := &review{f, f.Text("text", form.Required, form.MaxLength(500))}
	r.Text.Check(func(s string) error {
		if strings.TrimSpace(s) == "" {
			return errors.New("Write something first.")
		}
		return nil
	})
	return r
}

func (s *Shop) reviewList(c *Context) (Node, error) {
	id := c.Param("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	f := newReview()
	if f.Submitted(c) {
		s.reviews[id] = append(s.reviews[id], strings.TrimSpace(f.Text.Value()))
		c.Redirect("/albums/" + id + "/reviews")
		return Node{}, nil
	}
	return Section(ID("reviews"),
		H2(Text("Reviews")),
		Ul(Map(s.reviews[id], func(text string) Node { return Li(Text(text)) })),
		f.Render(
			f.Text.Label("Review"),
			f.Text.Input(),
			f.Text.Problem(),
			Unsent(Text("There is no connection. Try again later.")),
			Button(Text("Add")))), nil
}

func (s *Shop) time(c *Context) (Node, error) {
	return P(ID("time"), Text("It is "+time.Now().Format(time.TimeOnly))), nil
}
