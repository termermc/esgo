package compiler

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/tools/go/packages"
)

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return string(h[:])
}

// fileState is what is known about a source file.
type fileState struct {
	modTime time.Time
	size    int64
	readAt  time.Time
	data    []byte
	hash    string
	header  string   // everything that go list looks at
	embeds  []string // files in go:embed comments
}

// modTimeGranularity is how close two writes can be while giving a file the same
// modification time, on the file systems where that is the longest.
const modTimeGranularity = 2 * time.Second

// readFile returns the current state of a file, reading it only if it could have
// changed.
func (c *Compiler) readFile(name string) (*fileState, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	old := c.files[name]
	if old != nil && old.modTime.Equal(info.ModTime()) && old.size == info.Size() && old.readAt.Sub(old.modTime) > modTimeGranularity {
		return old, nil
	}
	f := &fileState{modTime: info.ModTime(), size: info.Size(), readAt: time.Now()}
	if f.data, err = os.ReadFile(name); err != nil {
		return nil, err
	}
	f.hash = hash(string(f.data))
	if old != nil && old.hash == f.hash {
		f.data, f.header, f.embeds = old.data, old.header, old.embeds
	} else if strings.HasSuffix(name, ".go") {
		f.header = header(f.data)
		f.embeds = findEmbeds(name, f.data)
	}
	c.files[name] = f
	return f, nil
}

// header returns the parts of a file that decide how it is built: its package
// name, imports, and build constraints.
func header(data []byte) string {
	f, err := parser.ParseFile(token.NewFileSet(), "", data, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return "invalid " + hash(string(data))
	}
	out := []string{f.Name.Name}
	for _, imp := range f.Imports {
		out = append(out, imp.Path.Value)
	}
	slices.Sort(out[1:])
	for _, g := range f.Comments {
		for _, c := range g.List {
			if c.Pos() < f.Package && (strings.HasPrefix(c.Text, "//go:build") || strings.HasPrefix(c.Text, "// +build")) {
				out = append(out, c.Text)
			}
		}
	}
	return strings.Join(out, "\n")
}

// pkgMeta is what the go command says about a package.
type pkgMeta struct {
	path, name string
	files      []string
	imports    map[string]string // import path to package path
	goVersion  string
}

// listing is the result of listing the packages that some patterns need.
type listing struct {
	roots []string
	pkgs  map[string]*pkgMeta // all but the standard library
	// dirs holds the state of each directory whose packages can change, and
	// config that of go.mod and similar files.
	dirs   map[string]string
	config map[string]string
}

// dirState describes the Go files in a directory, as far as go list looks.
func (c *Compiler) dirState(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "error " + err.Error()
	}
	var b strings.Builder
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name[0] == '_' || name[0] == '.' {
			continue
		}
		f, err := c.readFile(filepath.Join(dir, name))
		if err != nil {
			b.WriteString(name + " " + err.Error() + "\n")
			continue
		}
		b.WriteString(name + "\n" + f.header + "\n\n")
	}
	return b.String()
}

func configState(name string) string {
	data, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return ""
	} else if err != nil {
		return "error " + err.Error()
	}
	return hash(string(data))
}

// configFiles returns the files that could configure the go command in dir,
// including those that do not exist yet.
func (c *Compiler) configFiles(modules map[string]bool) ([]string, error) {
	dir, err := filepath.Abs(c.cfg.Dir)
	if err != nil {
		return nil, err
	}
	var out []string
	add := func(dir string) {
		for _, name := range []string{"go.mod", "go.sum", "go.work", "go.work.sum", "vendor/modules.txt"} {
			out = append(out, filepath.Join(dir, name))
		}
	}
	for {
		add(dir)
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	for mod := range modules {
		add(filepath.Dir(mod))
	}
	for _, e := range c.env() {
		if work, ok := strings.CutPrefix(e, "GOWORK="); ok && filepath.IsAbs(work) {
			out = append(out, work, strings.TrimSuffix(work, ".work")+".work.sum")
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func (c *Compiler) env() []string {
	return append(append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0"), c.cfg.Env...)
}

func (c *Compiler) goConfig(mode packages.LoadMode) *packages.Config {
	tags := append([]string{"esgo"}, c.cfg.Tags...)
	return &packages.Config{Mode: mode, Dir: c.cfg.Dir, Env: c.env(), BuildFlags: []string{"-tags=" + strings.Join(tags, ",")}}
}

// valid reports whether listing the packages again would give the same result.
func (c *Compiler) valid(l *listing) bool {
	for name, state := range l.config {
		if configState(name) != state {
			return false
		}
	}
	for dir, state := range l.dirs {
		if c.dirState(dir) != state {
			return false
		}
	}
	return true
}

// list finds the packages matching patterns, and those that they import.
func (c *Compiler) list(patterns []string) (*listing, []Diagnostic, error) {
	key := strings.Join(patterns, "\n")
	if l := c.listings[key]; l != nil && c.valid(l) {
		return l, nil, nil
	}
	delete(c.listings, key)
	c.stats.listed++
	found, err := packages.Load(c.goConfig(packages.NeedName|packages.NeedImports|packages.NeedDeps|packages.NeedModule|packages.NeedFiles), patterns...)
	if err != nil {
		return nil, nil, err
	}
	if len(found) == 0 {
		return nil, nil, errors.New("no packages matched")
	}
	l := &listing{pkgs: map[string]*pkgMeta{}, dirs: map[string]string{}, config: map[string]string{}}
	for _, p := range found {
		l.roots = append(l.roots, p.PkgPath)
	}
	var diags []Diagnostic
	modules := map[string]bool{}
	packages.Visit(found, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			diags = append(diags, goError(e))
		}
		if p.Module == nil && !slices.Contains(l.roots, p.PkgPath) {
			return
		}
		m := &pkgMeta{path: p.PkgPath, name: p.Name, files: p.GoFiles, imports: map[string]string{}}
		for path, dep := range p.Imports {
			m.imports[path] = dep.PkgPath
		}
		mutable := true
		if mod := p.Module; mod != nil {
			m.goVersion = mod.GoVersion
			// Downloaded modules never change.
			mutable = mod.Main || mod.Version == "" || mod.Replace != nil && mod.Replace.Version == ""
			if mutable && mod.GoMod != "" {
				modules[mod.GoMod] = true
			}
		}
		l.pkgs[m.path] = m
		if mutable && len(m.files) > 0 {
			dir := filepath.Dir(m.files[0])
			l.dirs[dir] = ""
		}
	})
	if len(diags) > 0 {
		// The go command uses paths relative to where it runs.
		for i, d := range diags {
			if d.Pos.Filename != "" && !filepath.IsAbs(d.Pos.Filename) {
				if abs, err := filepath.Abs(filepath.Join(c.cfg.Dir, d.Pos.Filename)); err == nil {
					diags[i].Pos.Filename = abs
				}
			}
		}
		return nil, diags, nil
	}
	for dir := range l.dirs {
		l.dirs[dir] = c.dirState(dir)
	}
	config, err := c.configFiles(modules)
	if err != nil {
		return nil, nil, err
	}
	for _, name := range config {
		l.config[name] = configState(name)
	}
	// Only go list knows which packages a pattern with ... matches.
	if !strings.Contains(key, "...") {
		c.listings[key] = l
	}
	return l, nil, nil
}

// findExports finds the compiled type information of standard library packages.
func (c *Compiler) findExports(l *listing) ([]Diagnostic, error) {
	need := map[string]bool{"syscall/js": true}
	for _, p := range l.pkgs {
		for _, dep := range p.imports {
			if l.pkgs[dep] == nil && dep != "unsafe" {
				need[dep] = true
			}
		}
	}
	var paths []string
	for p := range need {
		if c.exports[p] == "" {
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	slices.Sort(paths)
	pkgs, err := packages.Load(c.goConfig(packages.NeedName|packages.NeedExportFile), paths...)
	if err != nil {
		return nil, err
	}
	var diags []Diagnostic
	for _, p := range pkgs {
		for _, e := range p.Errors {
			diags = append(diags, goError(e))
		}
		if p.ExportFile == "" && len(p.Errors) == 0 {
			return nil, fmt.Errorf("the go command has no type information for %s", p.PkgPath)
		}
		c.exports[p.PkgPath] = p.ExportFile
	}
	return diags, nil
}
