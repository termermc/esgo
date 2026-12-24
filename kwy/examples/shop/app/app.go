// Package app is a small shop. All of it renders on the server or while building
// static files, except for the islands.
package app

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	. "pkg.termer.net/kwy"
	"pkg.termer.net/kwy/examples/shop/islands"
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

func New() (*App, *Shop) {
	s := &Shop{reviews: map[string][]string{}, Delay: func() { time.Sleep(time.Second) }}
	a := &App{Title: "Shop", Lang: "en", Layout: layout, Head: []Node{El("style", Text(style))}}
	a.Get("/", s.home)
	a.Get("/albums/{id}", s.album)
	a.Get("/albums/{id}/recommended", s.recommended)
	a.Get("/albums/{id}/reviews", s.showReviews)
	a.Post("/albums/{id}/reviews", s.addReview)
	a.Get("/time", s.time)
	return a, s
}

const style = `body { font: 16px/1.5 system-ui; max-width: 40rem; margin: 2rem auto; padding: 0 1rem }
.tall { height: 150vh }`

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
		Div(Class("tall")),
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
			P(Class("about"), Text(a.about)),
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
		P(Class("loads"), Text("Loaded "+strconv.Itoa(s.loads)+" times")),
		Island(islands.Counter, islands.CounterProps{Label: "Agree"}),
		Ul(Map(albums, func(a album) Node {
			return If(a.id != c.Param("id"), Li(Key(a.id), A(Href("/albums/"+a.id), Text(a.title))))
		}))), nil
}

func (s *Shop) showReviews(c *Context) (Node, error) { return s.reviewList(c, ""), nil }

func (s *Shop) reviewList(c *Context, problem string) Node {
	s.mu.Lock()
	defer s.mu.Unlock()
	url := "/albums/" + c.Param("id") + "/reviews"
	return Section(ID("reviews"),
		H2(Text("Reviews")),
		Ul(Map(s.reviews[c.Param("id")], func(text string) Node { return Li(Text(text)) })),
		If(problem != "", P(Attr("role", "alert"), Text(problem))),
		Form(Attr("method", "post"), Attr("action", url), Target("reviews"),
			Input(Attr("name", "text"), Attr("aria-label", "Review")),
			Button(Text("Add"))))
}

func (s *Shop) addReview(c *Context) (Node, error) {
	text := strings.TrimSpace(c.Form("text"))
	if text == "" {
		c.Status = http.StatusUnprocessableEntity
		return s.reviewList(c, "Write something first."), nil
	}
	s.mu.Lock()
	s.reviews[c.Param("id")] = append(s.reviews[c.Param("id")], text)
	s.mu.Unlock()
	if c.Framed {
		c.Redirect("/albums/" + c.Param("id") + "/reviews")
	} else {
		c.Redirect("/albums/" + c.Param("id")) // the browser has no JavaScript
	}
	return Node{}, nil
}

func (s *Shop) time(c *Context) (Node, error) {
	return P(ID("time"), Text("It is "+time.Now().Format(time.TimeOnly))), nil
}
