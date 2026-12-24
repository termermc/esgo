package build

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"pkg.termer.net/esgo/compiler"
	"pkg.termer.net/esgo/hot"
	"pkg.termer.net/kwy"
	"pkg.termer.net/kwy/css"
)

// Develop is like Assets, but for development: the code is compiled when a browser asks
// for it, and changes to it appear on open pages without loading them again. Only what
// runs in the browser changes, which is islands and routes of kwy.Run. New islands need
// a new call.
//
// Styles change on open pages too, if their CSS is a literal. The first ones are those of
// this program, so it must import the packages that have them.
//
// It writes nothing to cfg.Out, and ignores cfg.Manifest and cfg.Development. A
// Content-Security-Policy must allow 'unsafe-eval' for scripts, or pages load again
// instead.
func Develop(cfg Config) (*kwy.Assets, error) {
	d, err := newDeveloper(cfg)
	if err != nil {
		return nil, err
	}
	// The styles of this program, with changes that are found while a page is open.
	watch := newWatcher(d.dir)
	watch.scan()
	d.styles.see(watch.files, nil)
	d.styles.follow(css.Rules(), d.styles.source())
	var mu sync.Mutex
	var next time.Time
	d.hot.Status = func() (string, []string) {
		mu.Lock()
		if start := time.Now(); start.After(next) {
			if c := watch.scan(); c.any {
				d.styles.see(watch.files, c.files)
			}
			next = time.Now().Add(max(watchInterval, 20*time.Since(start)))
		}
		mu.Unlock()
		return d.styles.status()
	}
	d.alone = true
	islands, _, err := findIslands(d.dir, cfg.Packages)
	if err != nil {
		return nil, err
	}
	if err := d.setIslands(islands); err != nil {
		return nil, err
	}
	return kwy.NewAssets(d, d.manifest())
}

func newDeveloper(cfg Config) (*developer, error) {
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, err
	}
	urlPath, err := cfg.urlPath()
	if err != nil {
		return nil, err
	}
	return &developer{
		dir: dir, urlPath: urlPath, browser: cfg.Browser,
		// The packages must stay. Another program that uses the same directory writes the
		// same ones, unless its islands are different.
		gen: ".kwy/dev-" + shortHash(cfg.Browser+"\n"+strings.Join(cfg.Packages, "\n")),
		hot: hot.NewServer(compiler.Config{Dir: dir, SourceMaps: true, Output: func(f *compiler.File) error {
			// Whether a package has styles can change, and pages ignore others.
			if f.Package != "" && f.Code != "" {
				f.Code += announce([]string{f.Package})
			}
			return nil
		}}),
	}, nil
}

// setIslands changes which islands pages can have.
func (d *developer) setIslands(islands []island) error {
	patterns, ids, err := writeEntries(d.dir, d.gen, d.browser, islands)
	if err != nil {
		return err
	}
	if err := removeOthers(filepath.Join(d.dir, d.gen), append(slices.Clone(ids), "runtime", "server", "yaegi")); err != nil {
		return err
	}
	paths, styled, err := importPaths(d.dir, patterns)
	if err != nil {
		return err
	}
	m := manifest{Path: d.urlPath, Runtime: asset{File: startPath}, Islands: map[string]asset{}, Development: true, Styles: stylesPath, Styled: styled}
	files := map[string]string{}
	for i, is := range islands {
		m.Islands[is.name()] = asset{ID: ids[i]}
		files[ids[i]] = paths[i+1]
	}
	data, err := json.Marshal(m)
	if err != nil {
		return err
	}
	d.mu.Lock()
	d.runtime, d.islands, d.data = paths[0], files, data
	d.mu.Unlock()
	d.hot.SetPatterns(patterns...)
	go d.hot.Latest() // so that the first page does not wait for all of it
	return nil
}

func (d *developer) manifest() []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.data
}

// removeOthers removes the directories in dir that are not in keep.
func removeOthers(dir string, keep []string) error {
	list, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, d := range list {
		found := false
		for _, name := range keep {
			found = found || d.Name() == name
		}
		if !found {
			if err := os.RemoveAll(filepath.Join(dir, d.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// startPath is the script that each page loads.
const startPath = "@hot/start.js"

// stylesPath is where the current style sheets are. See Assets.styleURL in package kwy.
const stylesPath = "@css/"

// developer serves the code for the browser during development.
type developer struct {
	dir, gen, urlPath, browser string

	hot    *hot.Server
	styles liveStyles
	alone  bool // there is no DevServer, which adds the state to pages

	mu      sync.Mutex
	runtime string            // import path
	islands map[string]string // import paths by ID
	data    []byte            // the manifest
}

//go:embed develop.js
var developJS string

func (d *developer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	text := developJS
	path := strings.TrimPrefix(req.URL.Path, "/")
	if name, ok := strings.CutPrefix(path, stylesPath); ok {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		io.WriteString(w, d.styles.text(strings.TrimSuffix(name, "-dev.css")))
		return
	}
	switch path {
	case startPath:
		text = d.start()
	case "@hot/develop.js":
	default:
		d.hot.ServeHTTP(w, req)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	io.WriteString(w, text)
}

// start returns the script that loads the latest version. All modules of a page have
// the same version, including those of islands that load later, so URLs in HTML do not
// have one.
func (d *developer) start() string {
	d.mu.Lock()
	runtime, islands := d.runtime, d.islands
	d.mu.Unlock()
	version, errs := d.hot.Latest()
	paths := map[string]string{} // by ID
	files := map[string]string{} // by package
	if version != "" {
		for _, f := range d.hot.Version(version).Files {
			files[f.Package] = f.Path
		}
		for id, pkg := range islands {
			if files[pkg] == "" && len(errs) > 0 {
				version = "" // this version is from before there was this island
				break
			}
			paths[id] = files[pkg]
		}
	}
	options := map[string]any{"version": version, "islands": paths, "kwy": files[kwyPath], "runtime": files[runtime]}
	if d.alone {
		options["state"], _ = d.styles.status()
	}
	return fmt.Sprintf("import { start } from \"./develop.js\"\nawait start(%s)\n", quote(options))
}

func quote(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // not possible for strings
	}
	return string(b)
}
