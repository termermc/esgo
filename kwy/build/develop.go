package build

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"pkg.termer.net/esgo/compiler"
	"pkg.termer.net/esgo/hot"
	"pkg.termer.net/kwy"
)

// Develop is like Assets, but for development: the code is compiled when a browser asks
// for it, and changes to it appear on open pages without loading them again. Only what
// runs in the browser changes, which is islands and routes of kwy.Run. New islands need
// a new call.
//
// It writes nothing to cfg.Out, and ignores cfg.Manifest and cfg.Development. A
// Content-Security-Policy must allow 'unsafe-eval' for scripts, or pages load again
// instead.
func Develop(cfg Config) (*kwy.Assets, error) {
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, err
	}
	urlPath, err := cfg.urlPath()
	if err != nil {
		return nil, err
	}
	islands, err := findIslands(dir, cfg.Packages)
	if err != nil {
		return nil, err
	}
	// The packages must stay. Another program that uses the same directory writes the
	// same ones, unless its islands are different.
	gen := ".kwy/dev-" + shortHash(cfg.Browser+"\n"+strings.Join(cfg.Packages, "\n"))
	patterns, ids, err := writeEntries(dir, gen, cfg.Browser, islands)
	if err != nil {
		return nil, err
	}
	if err := removeOthers(filepath.Join(dir, gen), append(ids, "runtime")); err != nil {
		return nil, err
	}
	paths, err := importPaths(dir, patterns)
	if err != nil {
		return nil, err
	}
	d := &developer{hot: hot.NewServer(compiler.Config{Dir: dir, SourceMaps: true}, patterns...), runtime: paths[0], islands: map[string]string{}}
	m := manifest{Path: urlPath, Runtime: asset{File: startPath}, Islands: map[string]asset{}, Development: true}
	for i, is := range islands {
		m.Islands[is.name()] = asset{ID: ids[i]}
		d.islands[ids[i]] = paths[i+1]
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	go d.hot.Latest() // so that the first page does not wait for all of it
	return kwy.NewAssets(d, data)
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

// developer serves the code for the browser during development.
type developer struct {
	hot     *hot.Server
	runtime string            // import path
	islands map[string]string // import paths by ID
}

func (d *developer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if strings.TrimPrefix(req.URL.Path, "/") != startPath {
		d.hot.ServeHTTP(w, req)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, d.start())
}

// start returns the script that loads the latest version. All modules of a page have
// the same version, including those of islands that load later, so URLs in HTML do not
// have one.
func (d *developer) start() string {
	version, _ := d.hot.Latest()
	if version == "" {
		// This shows the errors, and loads the page again once they are fixed.
		return "import { connect } from \"./client.js\"\nconnect({ version: \"\" })\n"
	}
	files := map[string]string{} // by package
	for _, f := range d.hot.Version(version).Files {
		files[f.Package] = f.Path
	}
	islands := map[string]string{}
	for id, pkg := range d.islands {
		islands[id] = files[pkg]
	}
	return fmt.Sprintf(`import { connect } from "./client.js"
const version = %s
const islands = %s
const base = new URL("../@" + version + "/", import.meta.url).href
const kwy = await import(base + %s)
kwy.Develop((id) => base + islands[id])
connect({ version, updated: ({ latest, stale }) => kwy.Refresh(latest, stale) })
await import(base + %s)
`, quote(version), quote(islands), quote(files[kwyPath]), quote(files[d.runtime]))
}

func quote(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // not possible for strings
	}
	return string(b)
}
