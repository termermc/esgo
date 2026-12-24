package app

import (
	"strings"

	. "pkg.termer.net/kwy"
)

// Server is a server that the user added.
type Server struct {
	ID, Name string
	Online   bool
	Users    []string
}

// State is what the app knows. It would come from an API.
type State struct {
	servers   []*Server
	listeners map[int]func()
	next      int
}

func NewState() *State {
	return &State{listeners: map[int]func(){}, servers: []*Server{
		{ID: "a1", Name: "Attic", Online: true, Users: []string{"ann", "bo"}},
		{ID: "b2", Name: "Basement", Users: []string{"cy"}},
	}}
}

func (s *State) Find(id string) *Server {
	for _, srv := range s.servers {
		if srv.ID == id {
			return srv
		}
	}
	return nil
}

// Watch renders a component again whenever the state changes.
func (s *State) Watch[P any](h *Handle[P]) {
	id := s.next
	s.next++
	h.Mounted(func() { s.listeners[id] = func() { h.Update() } })
	h.Cleanup(func() { delete(s.listeners, id) })
}

func (s *State) changed() {
	for _, f := range s.listeners {
		f()
	}
}

func (s *State) Toggle(id string) {
	if srv := s.Find(id); srv != nil {
		srv.Online = !srv.Online
		s.changed()
	}
}

func (s *State) Add(name string) *Server {
	srv := &Server{ID: strings.ToLower(name), Name: name}
	s.servers = append(s.servers, srv)
	s.changed()
	return srv
}

// Search returns the users whose name contains a text, and their servers.
func (s *State) Search(text string) []Result {
	var out []Result
	for _, srv := range s.servers {
		for _, user := range srv.Users {
			if strings.Contains(user, text) {
				out = append(out, Result{srv, user})
			}
		}
	}
	return out
}

type Result struct {
	Server *Server
	User   string
}
