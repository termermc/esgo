package compiler

import (
	"cmp"
	"crypto/sha256"
	"encoding/base32"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// A bundle puts the program in as few files as possible. It is made of units,
// which are packages and polyfills. The files are called chunks. Each unit is in
// one chunk, with the units that are needed by the same pages and dynamic
// imports.
//
// Names are the import path and name of what they refer to, joined by a dot. The
// path is empty for polyfills. The name of a whole module is "*" and its path.
type bundle struct {
	*program
	units  map[string]*bundleUnit
	order  []*bundleUnit // dependencies first
	starts []*bundleUnit // the requested packages, then those that are imported dynamically
	chunks []*chunk
	inline map[string]ir.Expr // constants to use the value of
	needed []string           // polyfills to generate
}

type bundleUnit struct {
	id     string
	index  int
	g      *gen // or nil for polyfills
	parts  *moduleParts
	src    polyfill
	static []*bundleUnit
	dyn    []*bundleUnit
	loads  []string        // packages it imports dynamically, also external ones
	global map[string]bool // JavaScript globals it uses
	counts map[string]int  // names it refers to, and how often
	root   bool
	chunk  *chunk

	// For starts, by unit index:
	reach   []bool // what importing it loads
	already []bool // what is always loaded before it is
}

func (u *bundleUnit) effects() bool { return u.g != nil && ownEffects(u.g.pkg) }

// chunk is a file of a bundle.
type chunk struct {
	*bundle
	units   []*bundleUnit
	names   map[string]string // what everything it refers to is called in it
	uses    map[string]bool   // names from other chunks and modules
	exports map[string]bool   // names that other chunks use
	naming  bool              // the results of refer are not used in the output
	texts   []string          // polyfills

	path string // the name to use for its file
	file string // its file, with a placeholder instead of the hash
	code string
	smap string
	deps []Import
}

const hashSize = 8

func symKey(s *ir.Sym) string {
	if s == nil {
		return ""
	}
	return s.Pkg + "." + s.Name
}

// inlined returns the value to use instead of a constant, or nil.
func (g *gen) inlined(s *ir.Sym) ir.Expr {
	if g.bundle == nil || s.Kind != ir.SymConst {
		return nil
	}
	return g.bundle.inline[symKey(s)]
}

// refer returns how a package in this chunk refers to a name.
func (c *chunk) refer(g *gen, pkg, name string) string {
	key := pkg + "." + name
	if pkg == "" {
		if !c.naming {
			c.need(name)
		}
	} else if module := "*" + pkg; g.pkg.dynamic[pkg] || g.isExternal(pkg) {
		if !c.naming {
			c.uses[module] = true
		}
		if !g.isExternal(pkg) {
			other := c.bundle.units[pkg].chunk
			if !c.naming {
				other.exports[key] = true
			}
			name = other.names[key]
		}
		return c.names[module] + "." + name
	}
	if other := c.bundle.units[unitID(pkg, name)].chunk; other != c && !c.naming {
		c.uses[key] = true
		other.exports[key] = true
	}
	return c.names[key]
}

func unitID(pkg, name string) string {
	if pkg == "" {
		return "." + name
	}
	return pkg
}

// need makes sure that a polyfill is in the output.
func (b *bundle) need(name string) {
	if !slices.Contains(b.needed, name) {
		b.needed = append(b.needed, name)
	}
}

// bundle returns the program as chunks.
func (p *program) bundle(pkgs []*loweredPkg, roots []*source, paths map[string]string, states map[*ir.TypeInfo]string) (*Result, int, error) {
	b := &bundle{program: p, units: map[string]*bundleUnit{}, inline: map[string]ir.Expr{}}
	add := func(u *bundleUnit) {
		u.index = len(b.order)
		u.counts = map[string]int{}
		b.units[u.id] = u
		b.order = append(b.order, u)
	}
	for _, src := range polyfills {
		add(&bundleUnit{id: "." + src.name, src: src})
	}
	for _, pkg := range pkgs {
		g := &gen{program: p, bundle: b, pkg: pkg, path: paths[pkg.path], paths: paths, names: map[*ir.Sym]string{}, imports: map[string]string{}, polyfills: map[string]bool{}, states: states}
		add(&bundleUnit{id: pkg.path, g: g, parts: g.collect(), root: slices.Contains(roots, pkg.source)})
	}
	b.chooseConsts()
	for _, u := range b.order {
		b.findDeps(u)
	}
	b.findStarts()
	b.makeChunks(paths)
	for _, c := range b.chunks {
		c.chooseNames()
	}

	bodies := map[*bundleUnit][]js.Stmt{}
	for _, c := range b.chunks {
		for _, u := range c.units {
			if u.g == nil {
				continue
			}
			c.naming = true
			u.g.nameLocals(u.parts.everything)
			c.naming = false
			for _, it := range u.g.body(u.parts) {
				bodies[u] = append(bodies[u], it.stmt)
			}
		}
	}
	// Polyfills can need others.
	for i := 0; i < len(b.needed); i++ {
		u := b.units["."+b.needed[i]]
		bodies[u] = []js.Stmt{js.Raw{Text: u.chunk.polyfill(u.src)}}
	}

	for _, c := range b.chunks {
		c.print(bodies)
	}
	res := b.result(paths)
	for i := range res.Files {
		if err := p.finish(&res.Files[i]); err != nil {
			return nil, 0, err
		}
	}
	for _, r := range roots {
		res.Entries = append(res.Entries, b.units[r.path].chunk.file)
	}
	b.warnStatic(res)
	return res, len(pkgs), nil
}

// chooseConsts finds constants whose values are not longer than a name for them.
func (b *bundle) chooseConsts() {
	counts := map[string]int{}
	for _, u := range b.order {
		if u.g == nil {
			continue
		}
		for _, n := range u.parts.everything {
			ir.Walk(n, func(n any) bool {
				if ref, ok := n.(*ir.SymRef); ok && ref.Sym.Kind == ir.SymConst {
					counts[symKey(ref.Sym)]++
				}
				return true
			})
		}
	}
	for _, u := range b.order {
		if u.g == nil {
			continue
		}
		for _, d := range u.parts.consts {
			size := 0
			switch x := d.Init.(type) {
			case *ir.Lit:
				size = len(x.Text)
			case *ir.StrLit:
				size = len(js.Quote(x.Value))
			default:
				continue
			}
			const name, decl = 2, len(",ab=")
			if n := counts[symKey(d.Sym)]; n <= 1 || n*size <= decl+size+n*name {
				b.inline[symKey(d.Sym)] = d.Init
			}
		}
	}
}

// findDeps finds what a unit refers to.
func (b *bundle) findDeps(u *bundleUnit) {
	static, dynamic := map[*bundleUnit]bool{}, map[*bundleUnit]bool{}
	if u.g == nil {
		for _, name := range u.src.deps {
			static[b.units["."+name]] = true
			u.counts["."+name]++
		}
	} else {
		g := u.g
		g.eachRef(u.parts.everything, func(pkg, name string) {
			if g.pkg.dynamic[pkg] || g.isExternal(pkg) {
				u.counts["*"+pkg]++
				return
			}
			u.counts[pkg+"."+name]++
			static[b.units[pkg]] = true
		})
		u.global = map[string]bool{}
		for _, n := range u.parts.everything {
			ir.Walk(n, func(n any) bool {
				switch n := n.(type) {
				case *ir.Global:
					u.global[n.Name] = true
				case *ir.Dyn:
					u.loads = append(u.loads, n.Pkgs...)
				}
				for _, name := range g.implied(n) {
					if p := b.units["."+name]; p != nil {
						static[p] = true
						u.counts["."+name]++
					}
				}
				return true
			})
		}
		for _, imp := range g.effectImports() {
			if other := b.units[imp]; other != nil {
				static[other] = true
			}
		}
		slices.Sort(u.loads)
		u.loads = slices.Compact(u.loads)
		for _, imp := range u.loads {
			u.counts["*"+imp]++
			if other := b.units[imp]; other != nil {
				dynamic[other] = true
			}
		}
	}
	delete(static, u)
	byIndex := func(a, b *bundleUnit) int { return cmp.Compare(a.index, b.index) }
	u.static = slices.SortedFunc(maps.Keys(static), byIndex)
	u.dyn = slices.SortedFunc(maps.Keys(dynamic), byIndex)
}

// findStarts finds what is loaded separately, and what each of those loads.
func (b *bundle) findStarts() {
	start := func(u *bundleUnit) {
		if u.reach != nil {
			return
		}
		u.reach = make([]bool, len(b.order))
		var visit func(*bundleUnit)
		visit = func(at *bundleUnit) {
			if !u.reach[at.index] {
				u.reach[at.index] = true
				for _, d := range at.static {
					visit(d)
				}
			}
		}
		visit(u)
		b.starts = append(b.starts, u)
	}
	for _, u := range b.order {
		if u.root {
			start(u)
			u.already = make([]bool, len(b.order))
		}
	}
	for i := 0; i < len(b.starts); i++ {
		for _, u := range b.order {
			if b.starts[i].reach[u.index] {
				for _, d := range u.dyn {
					start(d)
				}
			}
		}
	}

	// A dynamic import does not have to load what is loaded wherever it is used.
	// It can then import from the module that is waiting for it, which would never
	// finish if that one's top level did the waiting. So main is not awaited, and
	// nothing else can wait there: async initializers are not supported.
	for changed := true; changed; {
		changed = false
		for _, s := range b.starts {
			if s.already == nil {
				continue // nothing is known to load it yet
			}
			for _, u := range b.order {
				if !s.reach[u.index] {
					continue
				}
				for _, d := range u.dyn {
					if d.root {
						continue
					}
					if d.already == nil {
						d.already = slices.Repeat([]bool{true}, len(b.order))
						changed = true
					}
					for i := range d.already {
						if d.already[i] && !s.reach[i] && !s.already[i] {
							d.already[i] = false
							changed = true
						}
					}
				}
			}
		}
	}
}

// makeChunks puts units that are loaded by the same starts in a chunk.
func (b *bundle) makeChunks(paths map[string]string) {
	byKey := map[string]*chunk{}
	for _, u := range b.order {
		key := make([]byte, len(b.starts))
		used := false
		for i, s := range b.starts {
			loads := s.reach[u.index] && !s.already[u.index]
			key[i] = bit(loads)
			used = used || loads
		}
		if !used {
			continue
		}
		c := byKey[string(key)]
		if c == nil {
			c = &chunk{bundle: b, names: map[string]string{}, uses: map[string]bool{}, exports: map[string]bool{}}
			byKey[string(key)] = c
			b.chunks = append(b.chunks, c)
		}
		c.units = append(c.units, u)
		u.chunk = c
		if u.g != nil {
			u.g.chunk = c
		}
	}
	for i, c := range b.chunks {
		c.path = "shared.js"
		if s := c.start(); s != nil {
			c.path = path.Base(paths[s.id])
		}
		// The hash replaces this without moving anything.
		c.file = strings.TrimSuffix(c.path, ".js") + "-@" + leftPad(strconv.Itoa(i), hashSize-1) + ".js"
	}
}

func leftPad(s string, n int) string { return strings.Repeat("0", max(0, n-len(s))) + s }

// start returns the package that the chunk is for, or nil if it is shared.
func (c *chunk) start() *bundleUnit {
	var out *bundleUnit
	for _, u := range c.units {
		if u.reach != nil && (out == nil || u.root) {
			out = u
		}
	}
	return out
}

// public calls f for each name that a requested package exports.
func (u *bundleUnit) public(f func(*ir.Sym)) {
	if u.root && u.g.pkg.name != "main" {
		u.g.eachName(u.parts, func(s *ir.Sym) {
			if s.Exported {
				f(s)
			}
		})
	}
}

// notTopLevel holds names that generated code uses for some variables.
var notTopLevel = []string{"a", "b", "e", "x"}

// chooseNames gives everything that the chunk refers to a short name.
func (c *chunk) chooseNames() {
	taken := map[string]bool{}
	for _, name := range notTopLevel {
		taken[name] = true
	}
	counts := map[string]int{}
	declare := func(key string) { counts[key] += 0 }
	for _, u := range c.units {
		if u.g == nil {
			declare(u.id)
			for key, n := range u.counts {
				counts[key] += n
			}
			continue
		}
		u.public(func(s *ir.Sym) {
			taken[s.Name] = true
			declare(symKey(s))
		})
		u.g.eachName(u.parts, func(s *ir.Sym) {
			if u.g.inlined(s) == nil {
				declare(symKey(s))
			}
		})
		for _, ti := range u.parts.types {
			if ti.NeedCopy {
				declare(symKey(ti.Sym) + "_copy")
			}
			if ti.NeedEq {
				declare(symKey(ti.Sym) + "_equal")
			}
		}
		for key, n := range u.counts {
			counts[key] += n
		}
		for _, imp := range u.g.pkg.imports {
			if u.g.isExternal(imp) {
				declare("*" + imp)
			}
		}
		maps.Copy(taken, u.global)
	}
	keys := slices.SortedFunc(maps.Keys(counts), func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), cmp.Compare(a, b))
	})
	i := 0
	for _, key := range keys {
		c.names[key], i = shortName(taken, i)
	}
	for _, u := range c.units {
		if u.g == nil {
			continue
		}
		u.g.eachName(u.parts, func(s *ir.Sym) { u.g.names[s] = c.names[symKey(s)] })
		for key, name := range c.names {
			if imp, ok := strings.CutPrefix(key, "*"); ok {
				u.g.imports[imp] = name
			}
		}
	}
}

// shortName returns the first name from the i-th that is not taken, takes it, and
// returns where to continue.
func shortName(taken map[string]bool, i int) (string, int) {
	for ; ; i++ {
		name := js.ShortName(i)
		if !taken[name] && !js.IsReserved(name) {
			taken[name] = true
			return name, i + 1
		}
	}
}

// print generates the chunk's code.
func (c *chunk) print(bodies map[*bundleUnit][]js.Stmt) {
	var out []js.Stmt
	from := map[*chunk][]string{}
	var modules []string
	for _, key := range slices.Sorted(maps.Keys(c.uses)) {
		if pkg, ok := strings.CutPrefix(key, "*"); ok {
			if c.isExternal(pkg) {
				modules = append(modules, pkg)
			}
			continue
		}
		pkg, name := key[:strings.LastIndexByte(key, '.')], key[strings.LastIndexByte(key, '.')+1:]
		other := c.bundle.units[unitID(pkg, name)].chunk
		item := other.names[key]
		if own := c.names[key]; own != item {
			item += " as " + own
		}
		from[other] = append(from[other], item)
	}
	// Loading a package also loads what it imports.
	for _, s := range c.units {
		if s.reach == nil {
			continue
		}
		for _, u := range c.order {
			if s.reach[u.index] && !s.already[u.index] && u.effects() && u.chunk != c && from[u.chunk] == nil {
				from[u.chunk] = []string{}
			}
		}
	}
	for _, other := range c.bundle.chunks {
		if names, ok := from[other]; ok {
			out = append(out, js.Import{Names: names, From: "./" + other.file})
			i := Import{Path: other.file}
			if s := other.start(); s != nil {
				i.Package = s.id
			}
			c.deps = append(c.deps, i)
		}
	}
	external := map[string]bool{} // also if they are not used
	for _, u := range c.units {
		if u.g == nil {
			continue
		}
		for _, imp := range u.g.effectImports() {
			if u.g.isExternal(imp) && !external[imp] {
				external[imp] = true
				if !slices.Contains(modules, imp) {
					modules = append(modules, imp)
				}
			}
		}
	}
	dynamic := map[string]bool{}
	for _, u := range c.units {
		for _, imp := range u.loads {
			dynamic[imp] = true
		}
	}
	for _, imp := range modules {
		if dynamic[imp] && !external[imp] && !c.staticExternal(imp) {
			continue
		}
		i := js.Import{From: c.sources[imp].external}
		if c.uses["*"+imp] {
			i.Namespace = c.names["*"+imp]
		}
		out = append(out, i)
		c.deps = append(c.deps, Import{Path: i.From, Package: imp})
	}
	for _, u := range c.units {
		if u.g == nil {
			continue
		}
		for _, d := range u.parts.modules {
			out = append(out, js.Import{Namespace: u.g.names[d.Sym], From: d.Module})
			c.deps = append(c.deps, Import{Path: d.Module})
		}
	}
	for _, imp := range slices.Sorted(maps.Keys(dynamic)) {
		i := Import{Path: c.sources[imp].external, Package: imp, Dynamic: true}
		if u := c.bundle.units[imp]; u != nil {
			i.Path = u.chunk.file
		}
		c.deps = append(c.deps, i)
	}

	var pkgs []*loweredPkg
	for _, u := range c.units {
		out = append(out, bodies[u]...)
		if u.g != nil {
			pkgs = append(pkgs, u.g.pkg)
		}
	}
	var exports []string
	for _, key := range slices.Sorted(maps.Keys(c.exports)) {
		exports = append(exports, c.names[key])
	}
	for _, u := range c.units {
		u.public(func(s *ir.Sym) { exports = append(exports, c.names[symKey(s)]+" as "+s.Name) })
	}
	if len(exports) > 0 {
		out = append(out, js.ExportDecl{Names: exports})
	}
	code, marks := js.PrintMin(out)
	c.code = code
	if c.cfg.SourceMaps && code != "" {
		c.smap = c.sourceMap(c.file, pkgs, marks)
	}
}

// staticExternal reports whether a package in the chunk imports an external one
// in the normal way.
func (c *chunk) staticExternal(imp string) bool {
	return slices.ContainsFunc(c.units, func(u *bundleUnit) bool {
		return u.g != nil && u.counts["*"+imp] > 0 && !u.g.pkg.dynamic[imp]
	})
}

// result gives each chunk its final file name, which depends on its code and on
// that of every chunk that it can load.
func (b *bundle) result(paths map[string]string) *Result {
	res := &Result{}
	var keep []*chunk
	for _, c := range b.chunks {
		if c.code != "" || c.start() != nil {
			keep = append(keep, c)
		}
	}
	byFile := map[string]*chunk{}
	for _, c := range keep {
		byFile[c.file] = c
	}
	// The placeholders are the same if the program is, but they do depend on other
	// chunks, so they do not count.
	var blank []string
	for _, c := range keep {
		blank = append(blank, c.file, c.path)
	}
	blanker := strings.NewReplacer(blank...)
	own := map[*chunk]string{}
	for _, c := range keep {
		text := c.path
		if s := c.start(); s != nil {
			text = paths[s.id]
		}
		own[c] = hash(text + "\n" + blanker.Replace(c.code))
	}
	var final []string
	for _, c := range keep {
		h := sha256.New()
		seen := map[*chunk]bool{c: true}
		for queue := []*chunk{c}; len(queue) > 0; queue = queue[1:] {
			h.Write([]byte(own[queue[0]]))
			for _, d := range queue[0].deps {
				if other := byFile[d.Path]; other != nil && !seen[other] {
					seen[other] = true
					queue = append(queue, other)
				}
			}
		}
		sum := strings.ToLower(base32.StdEncoding.EncodeToString(h.Sum(nil))[:hashSize])
		final = append(final, c.file, strings.TrimSuffix(c.path, ".js")+"-"+sum+".js")
	}
	names := strings.NewReplacer(final...)
	for _, c := range keep {
		f := File{Path: names.Replace(c.file), Code: names.Replace(c.code), SourceMap: names.Replace(c.smap)}
		if s := c.start(); s != nil {
			f.Package = s.id
		}
		for _, d := range c.deps {
			d.Path = names.Replace(d.Path)
			f.Imports = append(f.Imports, d)
		}
		for _, u := range c.units {
			if u.g != nil {
				f.Packages = append(f.Packages, u.id)
			}
		}
		res.Files = append(res.Files, f)
	}
	for _, c := range b.chunks {
		c.file = names.Replace(c.file)
	}
	slices.SortFunc(res.Files, func(a, b File) int { return cmp.Compare(a.Path, b.Path) })
	return res
}

// warnStatic finds the same problems as for a program that is not bundled.
func (b *bundle) warnStatic(res *Result) {
	var fake Result
	for _, u := range b.order {
		if u.g == nil {
			continue
		}
		f := File{Path: u.id, Package: u.id}
		for _, d := range u.static {
			if d.g != nil {
				f.Imports = append(f.Imports, Import{Path: d.id, Package: d.id})
			}
		}
		for _, d := range u.dyn {
			f.Imports = append(f.Imports, Import{Path: d.id, Package: d.id, Dynamic: true})
		}
		if u.root {
			fake.Entries = append(fake.Entries, u.id)
		}
		fake.Files = append(fake.Files, f)
	}
	b.program.warnStatic(&fake)
	res.Warnings = fake.Warnings
}

// isExternal reports whether a package is not compiled. Some that esgo handles
// itself, such as meta, have no source.
func (p *program) isExternal(pkg string) bool {
	s := p.sources[pkg]
	return s != nil && s.external != ""
}
