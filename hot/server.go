package hot

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"pkg.termer.net/esgo/compiler"
)

//go:embed client.js
var client string

// Client returns the JavaScript module that applies updates in a browser. A
// Server serves it at @hot/client.js.
func Client() string { return client }

// maxVersions limits how many versions a Server keeps. Pages with an older one
// reload at the next change.
const maxVersions = 100

// Server is an HTTP handler that serves a program's modules, and tells pages how
// to update them when the source code changes. Use http.StripPrefix to serve it
// below a path.
//
// All modules of a page must have the same version, so a request for main.js is
// redirected to a path with the current version, such as @1/main.js.
type Server struct {
	// NeedsReload decides which changes can be applied without loading the page
	// again. The default is the function NeedsReload.
	NeedsReload func(compiler.Change) string
	// Interval is how often to look for changes while a page is connected. The
	// default is 50 ms. If that takes long, it happens less often.
	Interval time.Duration
	// Status, if set, returns the state of anything else that a page depends on, and
	// problems with it. It must be fast. Pages find out when the state is another than
	// the one that they had. See the options of connect in client.js.
	Status func() (state string, errs []string)

	compiler *compiler.Compiler
	patterns []string
	run      string // makes versions different each time the server starts

	mu       sync.Mutex
	count    int
	versions map[string]*compiler.Result
	order    []string
	errs     []string  // problems in the latest source code
	next     time.Time // when to look for changes again
}

const defaultInterval = 50 * time.Millisecond

// NewServer returns a Server for the packages matching patterns. It sets
// cfg.Development, and calls cfg.Output before preparing each module.
func NewServer(cfg compiler.Config, patterns ...string) *Server {
	cfg.Development = true
	output := cfg.Output
	cfg.Output = func(f *compiler.File) error {
		if output != nil {
			if err := output(f); err != nil {
				return err
			}
		}
		return Output(f)
	}
	return &Server{
		compiler: compiler.New(cfg), patterns: patterns, versions: map[string]*compiler.Result{},
		run: strconv.FormatInt(time.Now().UnixMilli(), 36),
	}
}

// Latest compiles the program if it changed. It returns the name of the latest
// version that compiled, or an empty string if there is none, and the problems in the
// current source code.
func (s *Server) Latest() (version string, errs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.build()
}

// SetPatterns changes which packages the program has.
func (s *Server) SetPatterns(patterns ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.patterns = patterns
	s.next = time.Time{}
}

// poll is like Latest, but several pages that call it cause no more work than one.
func (s *Server) poll() (version string, errs []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Now().Before(s.next) {
		return s.current(), s.errs
	}
	return s.build()
}

func (s *Server) interval() time.Duration {
	if s.Interval > 0 {
		return s.Interval
	}
	return defaultInterval
}

func (s *Server) current() string {
	if len(s.order) == 0 {
		return ""
	}
	return s.order[len(s.order)-1]
}

func (s *Server) build() (version string, errs []string) {
	if len(s.patterns) == 0 {
		return "", nil // see SetPatterns
	}
	start := time.Now()
	defer func() { s.next = time.Now().Add(max(s.interval()*9/10, time.Since(start))) }() // pages wait for the interval
	latest := s.current()
	res, err := s.compiler.Compile(s.patterns...)
	if err != nil {
		s.errs = nil
		var list compiler.Errors
		if errors.As(err, &list) {
			for _, d := range list {
				s.errs = append(s.errs, d.String())
			}
		} else {
			s.errs = []string{err.Error()}
		}
		return latest, s.errs
	}
	s.errs = nil
	if latest == "" || changed(s.versions[latest], res) {
		s.count++
		latest = s.run + "-" + strconv.Itoa(s.count)
		s.versions[latest] = res
		s.order = append(s.order, latest)
		if len(s.order) > maxVersions {
			delete(s.versions, s.order[0])
			s.order = s.order[1:]
		}
	} else {
		s.versions[latest] = res // for its source maps
	}
	return latest, nil
}

// changed reports whether any module is different, apart from source maps, which
// alone are no reason to update a page.
func changed(old, new *compiler.Result) bool {
	if len(old.Files) != len(new.Files) {
		return true
	}
	for i := range old.Files {
		if a, b := &old.Files[i], &new.Files[i]; a.Path != b.Path || a.Code != b.Code {
			return true
		}
	}
	return len(compiler.Diff(old, new)) > 0
}

// Version returns a version that Latest returned, or nil if the server does not have it
// anymore.
func (s *Server) Version(name string) *compiler.Result {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.versions[name]
}

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	switch name {
	case "@hot/client.js":
		send(w, "text/javascript; charset=utf-8", client)
		return
	case "@hot/events":
		s.events(w, r)
		return
	}
	version, path, ok := strings.Cut(strings.TrimPrefix(name, "@"), "/")
	if !strings.HasPrefix(name, "@") || !ok {
		latest, errs := s.Latest()
		if latest == "" {
			http.Error(w, strings.Join(errs, "\n"), http.StatusInternalServerError)
			return
		}
		// This is relative, since the prefix that was stripped is not known.
		w.Header().Set("Location", strings.Repeat("../", strings.Count(name, "/"))+"@"+latest+"/"+name)
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusTemporaryRedirect)
		return
	}
	if res := s.Version(version); res != nil {
		source, isMap := strings.CutSuffix(path, ".map")
		for _, f := range res.Files {
			switch {
			case f.Path != source:
			case !isMap:
				send(w, "text/javascript; charset=utf-8", f.Code)
				return
			case f.SourceMap != "":
				send(w, "application/json", f.SourceMap)
				return
			}
		}
	}
	http.NotFound(w, r)
}

func send(w http.ResponseWriter, contentType, text string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, text)
}

// message is what the server sends to a page. Only what changed is set.
type message struct {
	Errors *[]string `json:"errors,omitempty"`
	Update *Update   `json:"update,omitempty"`
	State  *string   `json:"state,omitempty"`
}

// events sends updates to a page for as long as it is open.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	flush := http.NewResponseController(w).Flush
	// The ID of the last event has the version that the page was updated to, and the
	// last state. Browsers send it when they connect again.
	loaded := r.FormValue("loaded")
	runs := r.Form.Has("loaded") // the page has the program
	applied, state := loaded, r.FormValue("state")
	if version, last, ok := strings.Cut(r.Header.Get("Last-Event-ID"), " "); ok {
		applied, state = version, last
	}
	if flush() != nil {
		return
	}
	needsReload := s.NeedsReload
	if needsReload == nil {
		needsReload = NeedsReload
	}
	shown := "" // the problems that the page knows about
	for {
		var m message
		latest, errs := s.poll()
		if runs && len(errs) == 0 && latest != applied {
			base, from, to := s.Version(loaded), s.Version(applied), s.Version(latest)
			m.Update = &Update{Reload: []string{"the page's version is not known anymore"}}
			if base != nil && from != nil && to != nil {
				u := Plan(base, from, to, needsReload)
				m.Update = &u
			}
			applied = latest
		}
		if s.Status != nil {
			now, more := s.Status()
			for _, e := range more {
				if !slices.Contains(errs, e) {
					errs = append(slices.Clip(errs), e)
				}
			}
			if now != state {
				state = now
				m.State = &now
			}
		}
		if text := strings.Join(errs, "\n"); text != shown {
			shown = text
			m.Errors = &errs
			if errs == nil {
				m.Errors = &[]string{}
			}
		}
		if m != (message{}) {
			data, err := json.Marshal(m)
			if err != nil {
				return
			}
			fmt.Fprintf(w, "id: %s %s\ndata: %s\n\n", applied, state, data)
			if flush() != nil {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(s.interval()):
		}
	}
}
