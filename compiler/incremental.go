package compiler

import (
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"io"
	"maps"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// Compiler compiles packages repeatedly. It keeps what it learned about each
// package, so that later compilations only redo what changed. The output is
// always the same as that of a new Compiler. It is safe for concurrent use, but
// compiles one thing at a time.
//
// Work is reused in steps:
//
//   - Packages are listed again if a go.mod file, or the names, imports, or build
//     constraints of any files changed.
//   - A package is type-checked again if its files changed, or if the API of a
//     package that it imports did.
//   - A package is lowered again if it was type-checked, or if the facts of a
//     package that it imports changed.
//   - A module is generated again if its package was lowered, or if whole-program
//     analysis had a different result for something it uses.
type Compiler struct {
	mu  sync.Mutex
	cfg Config

	files     map[string]*fileState
	listings  map[string]*listing
	exports   map[string]string // standard library packages to files
	units     map[string]*unit
	results   map[string]*lastResult
	program   *program
	std       types.ImporterFrom
	stdMu     sync.Mutex
	stats     stats
	id        int
	exportIDs atomic.Int64
}

// stats counts work, for tests.
type stats struct{ listed, checked, lowered, generated int }

type lastResult struct {
	key  string
	res  *Result
	errs Errors
}

// unit is what is kept about a package between compilations.
type unit struct {
	path   string
	parsed map[string]*parsedFile

	// Set by type checking. src is the latest version. exports is what importers
	// use: an older version, if its API is the same. This way, importers do not
	// need to be checked again.
	checkKey string
	checkID  int
	src      *source
	exports  *types.Package
	// exportID identifies exports. Comparing APIs is not enough: if one changes
	// and then changes back, there are two versions of its types, which Go treats
	// as different.
	exportID int
	// exportMethods holds the directives of interface methods in exports.
	exportMethods map[*types.Func]map[string]bool
	api           string   // a hash of everything that importers can see
	mentions      []string // other packages whose types are part of the API

	// Set by lowering.
	lowerKey string
	lowered  *loweredPkg
	diags    []Diagnostic
	facts    string   // a hash of what importers use to lower their calls
	keys     []string // of funcFacts that belong to this package
	dirs     []string // keys of directives
	methods  []*types.Func

	// Of the current compilation.
	failed bool
	errs   []Diagnostic
	done   chan struct{}
}

type parsedFile struct {
	hash   string
	file   *ast.File
	errs   []Diagnostic
	folded bool // code was removed, so it cannot be type-checked again
}

// New returns a Compiler. The configuration cannot change.
func New(cfg Config) *Compiler {
	c := &Compiler{cfg: cfg}
	c.reset()
	return c
}

// reset forgets everything.
func (c *Compiler) reset() {
	c.files = map[string]*fileState{}
	c.listings = map[string]*listing{}
	c.exports = map[string]string{}
	c.units = map[string]*unit{}
	c.results = map[string]*lastResult{}
	l := &loader{cfg: &c.cfg, fset: token.NewFileSet(), sources: map[string]*source{}}
	c.program = &program{
		loader: l, syms: map[string]*ir.Sym{}, types: map[string]*ir.TypeInfo{}, facts: map[string]*funcFacts{},
		directives: map[string]map[string]bool{}, methods: map[*types.Func]map[string]bool{},
		addrTypes: map[string]map[string]bool{}, polyfillFiles: map[string]File{},
	}
	c.std = importer.ForCompiler(l.fset, "gc", func(path string) (io.ReadCloser, error) {
		if c.exports[path] == "" {
			return nil, fmt.Errorf("no type information for %s", path)
		}
		return os.Open(c.exports[path])
	}).(types.ImporterFrom)
}

// Compile compiles the packages matching patterns, and what they import. If the
// source code has problems, the error is of type Errors.
func (c *Compiler) Compile(patterns ...string) (res *Result, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	// A bug here should not stop a program that embeds the compiler.
	defer func() {
		if r := recover(); r != nil {
			c.reset()
			res, err = nil, fmt.Errorf("esgo: internal error: %v\n%s", r, debug.Stack())
		}
	}()
	c.stats = stats{}
	for _, p := range patterns {
		if strings.HasSuffix(p, ".go") {
			return nil, fmt.Errorf("esgo: %s is a file; compile its package instead", p)
		}
	}
	l, diags, err := c.list(patterns)
	if err != nil {
		return nil, err
	}
	if len(diags) > 0 {
		return nil, sortDiags(diags)
	}
	if diags, err = c.findExports(l); err != nil {
		return nil, err
	}
	if len(diags) > 0 {
		return nil, sortDiags(diags)
	}

	order := l.order()
	key, err := c.inputs(l, order)
	if err != nil {
		return nil, err
	}
	name := strings.Join(patterns, "\n")
	if last := c.results[name]; last != nil && last.key == key {
		if last.errs != nil {
			return nil, slices.Clone(last.errs)
		}
		return last.res.clone(), nil
	}
	res, err = c.compile(l, order)
	last := &lastResult{key: key, res: res}
	if err != nil && !errors.As(err, &last.errs) {
		return nil, err
	}
	c.results[name] = last
	if err != nil {
		return nil, slices.Clone(last.errs)
	}
	return res.clone(), nil
}

func (r *Result) clone() *Result {
	return &Result{Files: slices.Clone(r.Files), Entries: slices.Clone(r.Entries), Warnings: slices.Clone(r.Warnings)}
}

// order returns the packages with dependencies first.
func (l *listing) order() []string {
	var out []string
	done := map[string]bool{}
	var visit func(p string)
	visit = func(p string) {
		if done[p] || l.pkgs[p] == nil {
			return
		}
		done[p] = true
		for _, dep := range slices.Sorted(maps.Values(l.pkgs[p].imports)) {
			visit(dep)
		}
		out = append(out, p)
	}
	for _, p := range l.roots {
		visit(p)
	}
	return out
}

// inputs returns a hash of everything that the output depends on.
func (c *Compiler) inputs(l *listing, order []string) (string, error) {
	var b strings.Builder
	for _, p := range order {
		m := l.pkgs[p]
		b.WriteString(p + " " + m.name + " " + m.goVersion + "\n")
		for _, name := range m.files {
			f, err := c.readFile(name)
			if err != nil {
				return "", err
			}
			b.WriteString(name + " " + f.hash + "\n")
			for _, e := range f.embeds {
				b.WriteString(e + " " + c.embedHash(e) + "\n")
			}
		}
	}
	return hash(b.String()), nil
}

func (c *Compiler) compile(l *listing, order []string) (*Result, error) {
	p := c.program
	js, err := c.importStd("syscall/js")
	if err != nil {
		return nil, err
	}
	p.js = js
	c.check(l, order)
	var errs []Diagnostic
	for _, path := range order {
		errs = append(errs, c.units[path].errs...)
	}
	if len(errs) > 0 {
		return nil, sortDiags(errs)
	}
	for _, path := range order {
		if path != metaPath {
			p.sources[path] = c.units[path].src
		}
	}

	// Lower packages after those that they import.
	p.lowered = nil
	p.diags = nil
	done := map[string]bool{}
	var visit func(path string) error
	visit = func(path string) error {
		if done[path] || path == metaPath || path == "syscall/js" || path == "unsafe" {
			return nil
		}
		done[path] = true
		if l.pkgs[path] == nil && c.units[path] == nil {
			s, err := p.loadStd(path)
			if err != nil {
				return err
			}
			if s == nil {
				return nil // unsupported, which is reported where it is used
			}
			c.units[path] = &unit{path: path, src: s, exports: s.types, checkID: c.nextID()}
		}
		u := c.units[path]
		for _, dep := range u.src.imports {
			if err := visit(dep); err != nil {
				return err
			}
		}
		if err := c.lower(u); err != nil {
			return err
		}
		p.lowered = append(p.lowered, u.lowered)
		errs = append(errs, u.diags...)
		return nil
	}
	var roots []*source
	for _, path := range l.roots {
		if path == metaPath {
			return nil, fmt.Errorf("esgo: %s cannot be compiled on its own", path)
		}
		if err := visit(path); err != nil {
			return nil, err
		}
		roots = append(roots, c.units[path].src)
	}
	if len(errs) > 0 {
		return nil, sortDiags(errs)
	}
	p.diags = nil
	p.prune(roots)
	if len(p.diags) > 0 {
		return nil, sortDiags(p.diags)
	}
	res, generated, err := p.generate(roots)
	c.stats.generated = generated
	return res, err
}

func (c *Compiler) nextID() int {
	c.id++
	return c.id
}

func (c *Compiler) importStd(path string) (*types.Package, error) {
	if path == "unsafe" {
		return types.Unsafe, nil
	}
	c.stdMu.Lock()
	defer c.stdMu.Unlock()
	return c.std.ImportFrom(path, "", 0)
}

// check type-checks the packages that need it, at the same time where possible.
func (c *Compiler) check(l *listing, order []string) {
	for _, path := range order {
		u := c.units[path]
		if u == nil {
			u = &unit{path: path, parsed: map[string]*parsedFile{}}
			c.units[path] = u
		}
		u.failed, u.errs, u.done = false, nil, make(chan struct{})
	}
	limit := make(chan struct{}, runtime.GOMAXPROCS(0))
	var mu sync.Mutex
	var panicked any
	for _, path := range order {
		u, m := c.units[path], l.pkgs[path]
		go func() {
			defer close(u.done)
			defer func() {
				if r := recover(); r != nil {
					mu.Lock()
					panicked = fmt.Sprintf("%v\n%s", r, debug.Stack())
					mu.Unlock()
					u.failed = true
				}
			}()
			key := fmt.Sprintf("%s %s %s\n", m.name, m.goVersion, c.cfg.External[path])
			for _, name := range m.files {
				key += name + " " + c.files[name].hash + "\n"
				for _, e := range c.files[name].embeds {
					key += e + " " + c.files[e].contentHash() + "\n"
				}
			}
			for _, dep := range slices.Sorted(maps.Values(m.imports)) {
				d := c.units[dep]
				if l.pkgs[dep] == nil {
					continue
				}
				<-d.done
				if d.failed {
					u.failed = true // its problems would only be confusing here
					return
				}
				key += fmt.Sprintln(dep, d.exportID)
			}
			if key = hash(key); u.checkKey == key {
				return
			}
			limit <- struct{}{}
			defer func() { <-limit }()
			c.checkPackage(l, u, m, key)
			mu.Lock()
			c.stats.checked++
			if !u.failed {
				u.checkID = c.nextID()
			}
			mu.Unlock()
		}()
	}
	for _, path := range order {
		<-c.units[path].done
	}
	if panicked != nil {
		panic(panicked)
	}
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

// checkPackage parses and type-checks a package. It changes the unit only if
// there are no errors.
func (c *Compiler) checkPackage(l *listing, u *unit, m *pkgMeta, key string) {
	fset := c.program.fset
	parsed := map[string]*parsedFile{}
	s := &source{path: m.path, name: m.name, external: c.cfg.External[m.path], info: newInfo(), embeds: map[string][]byte{}}
	// Positions must increase from one file to the next, since the order of some
	// output depends on them. If one file changed, all are parsed again.
	reuse := len(u.parsed) == len(m.files)
	for _, name := range m.files {
		p := u.parsed[name]
		reuse = reuse && p != nil && p.hash == c.files[name].hash && !p.folded
	}
	for _, name := range m.files {
		f := c.files[name]
		p := u.parsed[name]
		if !reuse {
			p = &parsedFile{hash: f.hash}
			var err error
			p.file, err = parser.ParseFile(fset, name, f.data, parser.ParseComments|parser.SkipObjectResolution)
			var list scanner.ErrorList
			if errors.As(err, &list) {
				for _, e := range list {
					p.errs = append(p.errs, Diagnostic{Pos: e.Pos, Message: e.Msg})
				}
			} else if err != nil {
				p.errs = append(p.errs, Diagnostic{Message: err.Error()})
			}
		}
		parsed[name] = p
		u.errs = append(u.errs, p.errs...)
		s.files = append(s.files, p.file)
		s.texts = append(s.texts, f.data)
		for _, e := range f.embeds {
			if file := c.files[e]; file != nil {
				s.embeds[e] = file.data
			}
		}
	}
	// forget removes the positions of files that are not used anymore.
	forget := func(files, keep map[string]*parsedFile) {
		for name, p := range files {
			if keep[name] != p && p.file != nil {
				if f := fset.File(p.file.FileStart); f != nil {
					fset.RemoveFile(f)
				}
			}
		}
	}
	if len(u.errs) == 0 {
		conf := types.Config{
			Importer: importerFunc(func(path string) (*types.Package, error) {
				if to := m.imports[path]; to != "" {
					path = to
				}
				if l.pkgs[path] != nil {
					return c.units[path].exports, nil
				}
				return c.importStd(path)
			}),
			Sizes: types.SizesFor("gc", "wasm"),
			Error: func(err error) {
				var e types.Error
				if errors.As(err, &e) {
					u.errs = append(u.errs, Diagnostic{Pos: e.Fset.Position(e.Pos), Message: e.Msg})
				} else {
					u.errs = append(u.errs, Diagnostic{Message: err.Error()})
				}
			},
		}
		if m.goVersion != "" {
			conf.GoVersion = "go" + m.goVersion
		}
		s.types, _ = conf.Check(m.path, fset, s.files, s.info)
	}
	if len(u.errs) > 0 {
		u.failed = true
		forget(parsed, u.parsed)
		return
	}
	forget(u.parsed, parsed)
	u.parsed = parsed
	for _, dep := range m.imports {
		s.imports = append(s.imports, dep)
	}
	slices.Sort(s.imports)
	s.numberLocals()
	c.program.collectDirectives(s)
	for _, p := range parsed {
		p.folded = s.fold(p.file)
	}
	api, mentions := s.api()
	for _, path := range mentions {
		if l.pkgs[path] != nil {
			api = hash(api + fmt.Sprintln(path, c.units[path].exportID))
		}
	}
	if u.exports == nil || u.api != api {
		u.exports, u.exportMethods = s.types, s.methods
		u.exportID = int(c.exportIDs.Add(1))
	}
	u.checkKey, u.src, u.api, u.mentions = key, s, api, mentions
}

// lower lowers a package if it, or something that it depends on, changed.
func (c *Compiler) lower(u *unit) error {
	p := c.program
	var b strings.Builder
	fmt.Fprintln(&b, u.checkID)
	for _, dep := range u.src.imports {
		if d := c.units[dep]; d != nil {
			b.WriteString(dep + " " + d.facts + "\n")
		}
	}
	key := hash(b.String())
	if u.lowered != nil && u.lowerKey == key {
		return nil
	}
	c.stats.lowered++

	// Remove what is known about the old version.
	for _, k := range u.keys {
		delete(p.facts, k)
	}
	for _, k := range u.dirs {
		delete(p.directives, k)
	}
	for _, fn := range u.methods {
		delete(p.methods, fn)
	}
	var codecs []*ir.JSON
	old := map[string]*ir.TypeInfo{}
	if u.lowered != nil {
		for k, ti := range p.types {
			if ti.Sym != nil && ti.Sym.Pkg == u.path {
				old[k] = ti
				ti.Stale = true
				for _, encode := range []bool{false, true} {
					if n := (&ir.JSON{Type: ti, Encode: encode}); n.Codec().Decl != nil {
						codecs = append(codecs, n)
					}
				}
			}
		}
	}
	u.dirs, u.methods = nil, nil
	for k, set := range u.src.directives {
		p.directives[k] = set
		u.dirs = append(u.dirs, k)
	}
	for _, methods := range []map[*types.Func]map[string]bool{u.src.methods, u.exportMethods} {
		for fn, set := range methods {
			p.methods[fn] = set
			u.methods = append(u.methods, fn)
		}
	}

	p.created, p.diags = nil, nil
	pkg, err := p.lowerPackage(u.src, codecs)
	if err != nil {
		return err
	}
	for k, ti := range old {
		if ti.Stale {
			delete(p.types, k)
		}
	}
	pkg.id = c.nextID()
	u.lowerKey, u.lowered, u.keys = key, pkg, p.created
	u.diags = append(slices.Clone(u.src.diags), p.diags...)
	facts := p.factsSummary(u.src)
	for _, path := range u.mentions {
		if d := c.units[path]; d != nil {
			facts = hash(facts + path + d.facts)
		}
	}
	u.facts = facts
	return nil
}
