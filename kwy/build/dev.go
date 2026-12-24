package build

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/tools/go/packages"

	"pkg.termer.net/kwy/css"
	"pkg.termer.net/kwy/dev"
	"pkg.termer.net/kwy/dev/process"
)

// DevServer serves an app for the command "kwy dev". It runs the app's server as another
// process, and changes it when its code does. A runner decides how. The code for the
// browser comes from Develop, so it changes sooner, and stays compiled.
//
// While a new server is prepared, the old one still answers. Requests only wait while it
// is replaced. Then open pages load their content again, and islands keep their state.
type DevServer struct {
	// Log is where to write what happens. The default is the standard logger.
	Log *log.Logger

	cfg    Config
	app    string // import path
	assets *developer
	watch  *watcher
	dir    string

	// These are only for Run.
	runner   runner
	program  string   // the last one that it built
	islands  bool     // they may have changed
	manifest []byte   // what the server has
	files    []string // may have changed since the server was loaded

	mu      sync.Mutex
	changed chan struct{} // closed when anything below changes
	current *server       // nil if there is none
	failed  bool          // there will be none until the code changes
	errs    []string
	runs    int
	id      string
}

// NewDevServer returns a server for the app in a package. Run must be called for it to
// answer. cfg is like for Develop, but Packages can be empty for those that the app uses.
func NewDevServer(cfg Config, app string) (*DevServer, error) {
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, err
	}
	pkgs, err := packages.Load(&packages.Config{Mode: packages.NeedName | packages.NeedFiles, Dir: dir}, app)
	if err != nil {
		return nil, err
	}
	if len(pkgs) != 1 || len(pkgs[0].GoFiles) == 0 {
		return nil, fmt.Errorf("kwy: %s is not a package", app)
	}
	if pkgs[0].Name == "main" {
		return nil, fmt.Errorf("kwy: %s is a main package, which nothing can import; the function Open must be in another one", app)
	}
	named := cfg
	named.Packages = append([]string{"server " + pkgs[0].PkgPath}, cfg.Packages...)
	assets, err := newDeveloper(named)
	if err != nil {
		return nil, err
	}
	d := &DevServer{
		Log: log.Default(), cfg: cfg, app: pkgs[0].PkgPath, assets: assets, watch: newWatcher(dir), dir: dir, islands: true,
		changed: make(chan struct{}), id: strconv.FormatInt(time.Now().UnixMilli(), 36),
	}
	assets.hot.Status = func() (string, []string) {
		d.mu.Lock()
		defer d.mu.Unlock()
		styles, errs := d.assets.styles.status()
		return d.state() + styles, append(slices.Clip(d.errs), errs...)
	}
	d.runner, err = newRebuilder(dir, assets.gen, d.app)
	return d, err
}

// Interpret makes functions of the app change without building it again, or losing the
// state of the server. An interpreter runs the packages that use Kwy, and the others are
// compiled. If it cannot run the app, all of it is compiled. It must be called before Run.
func (d *DevServer) Interpret() error {
	r, err := newInterpreter(d.dir, d.assets.gen, d.app)
	if err != nil {
		return err
	}
	d.runner = r
	return nil
}

// state returns what identifies the last server that was ready.
func (d *DevServer) state() string {
	if d.runs == 0 {
		return ""
	}
	return d.id + "-" + strconv.Itoa(d.runs)
}

// update changes the fields after mu, and tells everything that waits for that.
func (d *DevServer) update(f func()) {
	d.mu.Lock()
	defer d.mu.Unlock()
	f()
	close(d.changed)
	d.changed = make(chan struct{})
}

const watchInterval = 100 * time.Millisecond

// Run builds and runs the app until ctx is canceled.
func (d *DevServer) Run(ctx context.Context) {
	defer func() {
		d.mu.Lock()
		p := d.current
		d.mu.Unlock()
		d.update(func() { d.current, d.failed, d.errs = nil, true, []string{"kwy dev stopped"} })
		if p != nil {
			p.stop()
		}
	}()
	d.watch.scan()
	d.assets.styles.see(d.watch.files, nil)
	for ctx.Err() == nil {
		attempt, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			d.rebuild(attempt)
			close(done)
		}()
		for {
			start := time.Now()
			c := d.watch.scan()
			if c.any {
				c.files = d.assets.styles.see(d.watch.files, c.files)
				d.mu.Lock()
				failed := d.failed // styles can be the reason
				d.mu.Unlock()
				if len(c.files) == 0 && !c.islands && !c.removed && !failed {
					continue // pages get the styles from here
				}
				cancel() // what is being built is outdated
				<-done
				d.islands = d.islands || c.islands
				d.files = append(d.files, c.files...)
				break
			}
			select {
			case <-ctx.Done():
				cancel()
				<-done
				return
			case <-time.After(max(watchInterval, 20*time.Since(start))):
			}
		}
	}
}

// rebuild makes the server match the source code.
func (d *DevServer) rebuild(ctx context.Context) {
	start := time.Now()
	source := d.assets.styles.source()
	d.update(func() { d.failed = false })
	var islandsErr error
	scanned := make(chan struct{})
	go func() {
		defer close(scanned)
		if d.islands {
			islandsErr = d.updateIslands(ctx)
		}
	}()
	d.mu.Lock()
	old := d.current
	d.mu.Unlock()

	build := true
	if old != nil && d.runner.updates() {
		<-scanned
		if ctx.Err() != nil {
			return
		}
		// It must not stop in the middle, but it could hang.
		limit, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		manifest := d.assets.manifest()
		r, err := old.send(limit, process.Command{Manifest: manifest, Files: d.files})
		cancel()
		switch {
		case err != nil: // another server follows
		case r.Errors != nil:
			d.report(r.Errors)
			return
		case r.Restart != "":
			build = r.Rebuild
			d.Log.Printf("kwy: the server restarts, because %s", r.Restart)
		case islandsErr != nil:
			d.report(strings.Split(islandsErr.Error(), "\n"))
			return
		default:
			changed := r.Changed || !bytes.Equal(d.manifest, manifest)
			d.files, d.manifest = nil, manifest
			if changed {
				if err := d.followStyles(ctx, old, source); err != nil {
					d.Log.Print("kwy: ", err)
				}
			}
			d.update(func() {
				d.errs = nil
				if changed {
					d.runs++
				}
			})
			if changed {
				d.Log.Printf("kwy: updated the server in %v", time.Since(start).Round(time.Millisecond))
			}
			return
		}
	}

	var errs []string
	program, err := d.program, error(nil)
	if build || program == "" {
		d.program = ""
		program, errs, err = d.runner.build(ctx)
	}
	<-scanned
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		d.fallBack(ctx, err.Error())
		return
	}
	if errs == nil && islandsErr != nil {
		errs = strings.Split(islandsErr.Error(), "\n")
	}
	if errs != nil {
		d.report(errs)
		return
	}
	d.program = program
	if old != nil && d.runner.current(old) && bytes.Equal(d.manifest, d.assets.manifest()) {
		d.files = nil
		d.update(func() { d.errs = nil })
		return
	}

	next, ready, err := startServer(ctx, program, d.dir)
	if ctx.Err() != nil {
		if next != nil {
			next.stop()
		}
		return
	}
	if err == nil && (ready.Errors != nil || ready.Unsupported != "") {
		next.stop()
		if ready.Errors != nil {
			d.report(ready.Errors)
		} else {
			d.fallBack(ctx, ready.Unsupported)
		}
		return
	}
	// The new server may need something that the old one still has, such as a lock.
	d.update(func() { d.current = nil })
	if old != nil {
		old.stop()
	}
	var opened process.Reply
	manifest := d.assets.manifest()
	if err == nil {
		opened, err = next.send(ctx, process.Command{Manifest: manifest})
	}
	if err == nil {
		next.addr = opened.Addr
		err = d.followStyles(ctx, next, source)
	}
	if err != nil {
		if next != nil {
			next.stop()
		}
		if ctx.Err() != nil {
			return
		}
		d.update(func() { d.errs, d.failed = []string{err.Error()}, true })
		if _, ok := err.(exitError); !ok {
			d.Log.Print("kwy: ", err)
			return
		}
		d.Log.Print("kwy: the server stopped, and starts again when its code changes") // it wrote why
		return
	}
	next.proxy, next.idle = d.newProxy(opened.Addr)
	d.files, d.manifest = nil, manifest
	d.update(func() { d.current, d.errs, d.runs = next, nil, d.runs+1 })
	d.Log.Printf("kwy: the server is ready after %v", time.Since(start).Round(time.Millisecond))
	go func() {
		<-next.exited
		crashed := false
		d.update(func() {
			if crashed = d.current == next; crashed {
				d.current, d.failed, d.errs = nil, true, []string{next.problem()}
			}
		})
		if crashed {
			d.Log.Print("kwy: the server stopped, and starts again when its code changes")
		}
	}()
}

// followStyles gets the styles of a server that was built from source.
func (d *DevServer) followStyles(ctx context.Context, s *server, source map[string]*styleSource) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+s.addr+d.assets.urlPath+dev.StylesPath, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var rules []css.Rule
	if err := json.NewDecoder(res.Body).Decode(&rules); err != nil {
		return fmt.Errorf("the server did not send its styles: %w", err)
	}
	d.assets.styles.follow(rules, source)
	return nil
}

// fallBack compiles the server from now on, because another runner cannot run the app.
func (d *DevServer) fallBack(ctx context.Context, reason string) {
	select {
	case <-ctx.Done(): // the code changed in the middle, which may be the reason
		return
	case <-time.After(5 * watchInterval):
	}
	d.Log.Printf("kwy: compiling the server from now on, because the interpreter cannot run it: %s", reason)
	r, err := newRebuilder(d.dir, d.assets.gen, d.app)
	if err != nil {
		d.report([]string{err.Error()})
		return
	}
	d.runner, d.program = r, ""
	d.rebuild(ctx)
}

// updateIslands finds the islands, and makes the assets match them.
func (d *DevServer) updateIslands(ctx context.Context) error {
	islands, err := d.findIslands(ctx)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := d.assets.setIslands(islands); err != nil {
		return err
	}
	d.islands = false
	return nil
}

func (d *DevServer) report(errs []string) {
	d.update(func() { d.errs, d.failed = errs, true })
	d.Log.Print("kwy: ", strings.Join(errs, "\n"))
}

// findIslands finds the islands in the packages of the app, without those from the
// module cache.
func (d *DevServer) findIslands(ctx context.Context) ([]island, error) {
	patterns := d.cfg.Packages
	if len(patterns) == 0 {
		pkgs, err := packages.Load(&packages.Config{Context: ctx, Dir: d.assets.dir, Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedModule}, d.app)
		if err != nil {
			return nil, err
		}
		packages.Visit(pkgs, nil, func(p *packages.Package) {
			m := p.Module
			if m != nil && (m.Main || m.Replace != nil && m.Replace.Version == "") && p.PkgPath != kwyPath {
				patterns = append(patterns, p.PkgPath)
			}
		})
	}
	islands, _, err := findIslands(d.assets.dir, patterns)
	return islands, err
}

// ServeHTTP implements http.Handler.
func (d *DevServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if strings.HasPrefix(req.URL.Path, d.assets.urlPath) {
		http.StripPrefix(d.assets.urlPath, d.assets).ServeHTTP(w, req)
		return
	}
	for {
		d.mu.Lock()
		s, failed, errs, state, changed := d.current, d.failed, d.errs, d.state(), d.changed
		d.mu.Unlock()
		styles, _ := d.assets.styles.status()
		state += styles
		if s != nil {
			s.proxy.ServeHTTP(w, req.WithContext(context.WithValue(req.Context(), stateKey{}, state)))
			return
		}
		if failed {
			d.problem(w, http.StatusInternalServerError, state, errs)
			return
		}
		select {
		case <-changed:
		case <-req.Context().Done():
			return
		}
	}
}

// problem responds with a page that shows errors, and loads again once there is a new
// server.
func (d *DevServer) problem(w http.ResponseWriter, status int, state string, errs []string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><title>Error</title><pre id="esgo-errors">%s</pre>
<script type="module">
import { connect, showErrors } from %s
showErrors(%s)
connect({ version: null, state: %s, changed: () => location.reload(), errors: (list) => list.length > 0 && showErrors(list) })
</script>
`, html.EscapeString(strings.Join(errs, "\n")), quote(d.assets.urlPath+"@hot/client.js"), quote(errs), quote(state))
}
