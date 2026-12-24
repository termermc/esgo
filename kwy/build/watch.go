package build

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// watcher finds changes to the source code of a Go program: Go files, files that they
// embed, and go.mod files, in all modules that are not from the module cache.
type watcher struct {
	dir   string
	roots []string
	dirs  map[string]*watchedDir
	files map[string]*watchedFile
}

type watchedDir struct {
	modified time.Time
	files    []string // paths
	dirs     []string
}

type watchedFile struct {
	modified time.Time
	size     int64
	// For Go files.
	islands []string // code of calls to Island
	embeds  []string // patterns
	styles  *styleSource
}

// islandCall matches a call to kwy.Island up to its first argument, or something that
// looks like one.
var (
	islandCall = regexp.MustCompile(`\bIsland(?:\[[^\]]*\])?\(\s*[\w.]*`)
	embedLine  = regexp.MustCompile(`(?m)^//go:embed (.*)$`)
)

func newWatcher(dir string) *watcher {
	w := &watcher{dir: dir, dirs: map[string]*watchedDir{}, files: map[string]*watchedFile{}}
	w.findRoots()
	return w
}

// findRoots finds the directories of the modules.
func (w *watcher) findRoots() {
	cmd := exec.Command("go", "list", "-m", "-json=Main,Dir,Replace", "all")
	cmd.Dir = w.dir
	out, _ := cmd.Output() // it has what it found, even if there are errors
	w.roots = nil
	for d := json.NewDecoder(strings.NewReader(string(out))); d.More(); {
		var m struct {
			Main    bool
			Dir     string
			Replace *struct{ Version string }
		}
		if d.Decode(&m) != nil {
			break
		}
		if m.Dir != "" && (m.Main || m.Replace != nil && m.Replace.Version == "") {
			w.roots = append(w.roots, m.Dir)
		}
	}
	if len(w.roots) == 0 {
		w.roots = []string{w.dir}
	}
	cmd = exec.Command("go", "env", "GOWORK")
	cmd.Dir = w.dir
	if out, err := cmd.Output(); err == nil {
		if name := strings.TrimSpace(string(out)); filepath.IsAbs(name) {
			w.roots = append(w.roots, name)
		}
	}
}

// changes is what a watcher found since the last time.
type changes struct {
	any     bool
	islands bool // islands may have been added or removed
	removed bool // files
	files   []string
}

func (w *watcher) scan() changes {
	var c changes
	dirs, files := map[string]*watchedDir{}, map[string]*watchedFile{}
	modules := false
	check := func(name string, info fs.FileInfo) {
		if files[name] != nil {
			return
		}
		old := w.files[name]
		if old != nil && old.size == info.Size() && old.modified.Equal(info.ModTime()) {
			files[name] = old
			return
		}
		f := &watchedFile{modified: info.ModTime(), size: info.Size()}
		files[name] = f
		c.any = true
		c.files = append(c.files, name)
		switch filepath.Ext(name) {
		case ".mod", ".sum", ".work":
			modules = modules || old != nil
		case ".go":
			data, err := os.ReadFile(name)
			if err != nil {
				return // it was removed
			}
			text := string(data)
			if mayHaveStyles(text) {
				f.styles = &styleSource{file: name, text: text}
			}
			f.islands = islandCall.FindAllString(text, -1)
			for _, m := range embedLine.FindAllStringSubmatch(text, -1) {
				f.embeds = append(f.embeds, strings.Fields(m[1])...)
			}
			if old == nil && f.islands != nil || old != nil && !slices.Equal(old.islands, f.islands) {
				c.islands = true
			}
		}
	}
	checkPath := func(name string) {
		if info, err := os.Stat(name); err == nil && !info.IsDir() {
			check(name, info)
		}
	}
	var visit func(dir string, root bool)
	visit = func(dir string, root bool) {
		info, err := os.Stat(dir)
		if err != nil || dirs[dir] != nil {
			return
		}
		if !info.IsDir() { // go.work
			check(dir, info)
			return
		}
		d := w.dirs[dir]
		// Another change could follow so soon that the time is the same.
		if d == nil || !d.modified.Equal(info.ModTime()) || time.Since(d.modified) < 2*time.Second {
			d = &watchedDir{modified: info.ModTime()}
			list, _ := os.ReadDir(dir)
			for _, e := range list {
				name := e.Name()
				path := filepath.Join(dir, name)
				switch {
				case strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_"):
				case e.IsDir():
					if name != "node_modules" && name != "testdata" && name != "vendor" {
						d.dirs = append(d.dirs, path)
					}
				case name == "go.mod" && !root:
					dirs[dir] = &watchedDir{} // another module, which is a root if it is used
					return
				case strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go"), name == "go.mod", name == "go.sum":
					d.files = append(d.files, path)
				}
			}
		}
		dirs[dir] = d
		for _, name := range d.files {
			checkPath(name)
		}
		for _, name := range d.dirs {
			visit(name, slices.Contains(w.roots, name))
		}
	}
	for _, root := range w.roots {
		visit(root, true)
	}
	embeds := map[string][]string{} // patterns by directory
	for name, f := range files {
		if f.embeds != nil {
			embeds[filepath.Dir(name)] = append(embeds[filepath.Dir(name)], f.embeds...)
		}
	}
	for dir, patterns := range embeds {
		for _, pattern := range patterns {
			pattern = strings.TrimPrefix(strings.Trim(pattern, "\"`"), "all:")
			names, _ := filepath.Glob(filepath.Join(dir, filepath.FromSlash(pattern)))
			for _, name := range names {
				filepath.WalkDir(name, func(name string, d fs.DirEntry, err error) error {
					if err == nil && !d.IsDir() {
						checkPath(name)
					}
					return nil
				})
			}
		}
	}
	for name, old := range w.files {
		if files[name] == nil {
			c.any, c.removed = true, true
			c.files = append(c.files, name)
			c.islands = c.islands || old.islands != nil
		}
	}
	w.dirs, w.files = dirs, files
	if modules {
		w.findRoots()
	}
	return c
}
