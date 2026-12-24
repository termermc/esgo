package build

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"pkg.termer.net/kwy/dev/process"
)

// server is a process that runs an app. See package process.
type server struct {
	cmd     *exec.Cmd
	program os.FileInfo
	conn    net.Conn
	replies chan process.Reply // closed when the connection ends
	addr    string             // of the app
	proxy   *httputil.ReverseProxy
	idle    func()
	exited  chan struct{}
	output  tail
}

// exitError is the output of a server that stopped.
type exitError struct{ s *server }

func (e exitError) Error() string { return e.s.problem() }

func (s *server) problem() string {
	text := "the server stopped: " + s.cmd.ProcessState.String()
	if out := strings.TrimSpace(s.output.String()); out != "" {
		text += "\n" + out
	}
	return text
}

// startServer starts a program, and waits until it is ready to open the app.
func startServer(ctx context.Context, program, dir string) (*server, process.Reply, error) {
	var none process.Reply
	info, err := os.Stat(program)
	if err != nil {
		return nil, none, err
	}
	control, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, none, err
	}
	defer control.Close()
	token := rand.Text()
	settings, err := json.Marshal(process.Settings{Control: control.Addr().String(), Token: token})
	if err != nil {
		return nil, none, err
	}
	s := &server{cmd: exec.Command(program), program: info, exited: make(chan struct{}), replies: make(chan process.Reply)}
	s.cmd.Dir = dir
	s.cmd.Env = append(os.Environ(), process.Variable+"="+string(settings))
	s.cmd.Stdout = os.Stdout
	s.cmd.Stderr = io.MultiWriter(os.Stderr, &s.output)
	s.cmd.WaitDelay = time.Second
	if err := s.cmd.Start(); err != nil {
		return nil, none, err
	}
	go func() {
		s.cmd.Wait()
		close(s.exited)
	}()
	type connection struct {
		net.Conn
		replies *json.Decoder
		first   process.Reply
	}
	ready := make(chan connection)
	finished := make(chan struct{})
	defer close(finished)
	go func() {
		for {
			conn, err := control.Accept()
			if err != nil {
				return
			}
			go func() {
				c := connection{Conn: conn, replies: json.NewDecoder(conn)}
				if c.replies.Decode(&c.first) == nil && c.first.Token == token {
					select {
					case ready <- c:
						return
					case <-finished:
					}
				}
				conn.Close()
			}()
		}
	}()
	select {
	case <-ctx.Done():
		s.stop()
		return nil, none, ctx.Err()
	case <-s.exited:
		return nil, none, exitError{s}
	case c := <-ready:
		s.conn = c.Conn
		go func() {
			defer close(s.replies)
			for {
				var r process.Reply
				if c.replies.Decode(&r) != nil {
					return
				}
				select {
				case s.replies <- r:
				case <-s.exited:
					return
				}
			}
		}()
		return s, c.first, nil
	}
}

// send sends a command, and waits for the reply. After an error, the server cannot be
// used, except for requests.
func (s *server) send(ctx context.Context, c process.Command) (process.Reply, error) {
	var none process.Reply
	if err := json.NewEncoder(s.conn).Encode(c); err != nil {
		return none, s.wait(ctx, err)
	}
	select {
	case r, ok := <-s.replies:
		if !ok {
			return none, s.wait(ctx, errors.New("the server closed its connection"))
		}
		return r, nil
	case <-ctx.Done():
		return none, ctx.Err()
	}
}

// wait returns the output of the server if it stops soon, or err.
func (s *server) wait(ctx context.Context, err error) error {
	select {
	case <-s.exited:
		return exitError{s}
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Second):
		return err
	}
}

// stop stops the process, and waits for that.
func (s *server) stop() {
	if s.conn == nil || s.proxy == nil {
		s.cmd.Process.Kill() // the app is not open, or not completely
		<-s.exited
		if s.conn != nil {
			s.conn.Close()
		}
		return
	}
	s.conn.Close()
	select {
	case <-s.exited:
	case <-time.After(3 * time.Second):
		s.cmd.Process.Kill()
		<-s.exited
	}
	s.idle()
}

// stateKey is for the value of a request's context that has the state of its response.
type stateKey struct{}

func (d *DevServer) newProxy(addr string) (proxy *httputil.ReverseProxy, idle func()) {
	state := func(req *http.Request) string {
		s, _ := req.Context().Value(stateKey{}).(string)
		return s
	}
	transport := &http.Transport{DisableCompression: true, MaxIdleConnsPerHost: 100}
	return &httputil.ReverseProxy{
		Transport:     transport,
		FlushInterval: -1,
		Rewrite: func(r *httputil.ProxyRequest) {
			r.Out.URL.Scheme, r.Out.URL.Host = "http", addr
			r.Out.Host = r.In.Host
		},
		ModifyResponse: func(res *http.Response) error {
			res.Header.Add("Server-Timing", `app;desc="`+state(res.Request)+`"`) // see develop.js
			for i, policy := range res.Header["Content-Security-Policy"] {
				res.Header["Content-Security-Policy"][i] = allowEval(policy)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, req *http.Request, err error) {
			if req.Context().Err() == nil {
				d.problem(w, http.StatusBadGateway, state(req), []string{"the server did not answer: " + err.Error()})
			}
		},
	}, transport.CloseIdleConnections
}

// allowEval changes a Content-Security-Policy so that package hot works.
func allowEval(header string) string {
	const eval = "'unsafe-eval'"
	policies := strings.Split(header, ",")
	for i, policy := range policies {
		parts := strings.Split(policy, ";")
		find := func(name string) int {
			return slices.IndexFunc(parts, func(p string) bool {
				f := strings.Fields(p)
				return len(f) > 0 && strings.EqualFold(f[0], name)
			})
		}
		at := find("script-src")
		if at < 0 {
			if at = find("default-src"); at < 0 {
				continue
			}
			parts = append(parts, " script-src "+strings.Join(strings.Fields(parts[at])[1:], " "))
			at = len(parts) - 1
		}
		sources := slices.DeleteFunc(strings.Fields(parts[at]), func(s string) bool { return s == "'none'" || s == eval })
		parts[at] = " " + strings.Join(append(sources, eval), " ")
		policies[i] = strings.Join(parts, ";")
	}
	return strings.TrimSpace(strings.Join(policies, ","))
}

// tail keeps the end of what is written to it.
type tail struct {
	mu   sync.Mutex
	data []byte
}

const maxTail = 4000

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, b...)
	if len(t.data) > 2*maxTail {
		t.data = slices.Clone(t.data[len(t.data)-maxTail:])
	}
	return len(b), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.data[max(0, len(t.data)-maxTail):])
}
