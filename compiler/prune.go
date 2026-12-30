package compiler

import (
	"go/token"
	"go/types"
	"slices"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// prune finds what the program needs. In production, everything else is left out.
// Development builds keep everything, so that a package's output does not depend
// on the packages that import it.
func (p *program) prune(roots []*source) {
	if p.hasForbidden() {
		pr := p.reach(roots, false)
		pr.checkForbidden()
	}
	pr := p.reach(roots, p.cfg.Development)
	pr.findClashes()
	pr.helpers()
}

// reach finds what the roots need. If everything is set, it keeps all code, except
// in the standard library.
func (p *program) reach(roots []*source, everything bool) *pruner {
	pr := &pruner{
		program: p, decls: map[*ir.Sym]*ir.Decl{}, classes: map[*ir.Sym]*ir.TypeInfo{}, live: map[any]bool{}, methods: map[string]bool{},
		converted: map[*ir.TypeInfo]bool{}, crossRef: map[*ir.Sym]bool{}, polyfills: map[string]map[string]bool{}, asked: map[string]map[ir.Method]token.Pos{},
	}
	p.pruner = pr
	for _, ti := range p.types {
		// Forget the results of the last build.
		ti.Emit, ti.NeedCopy, ti.NeedEq, ti.Copied = false, false, false, false
		for _, f := range ti.Forwarders {
			f.Keep = false
		}
		if ti.Sym != nil {
			pr.classes[ti.Sym] = ti
		}
	}
	for _, pkg := range p.lowered {
		if pkg.external != "" {
			continue
		}
		for _, d := range pkg.decls {
			for _, s := range append(slices.Clone(d.Names), d.Sym) {
				if s != nil {
					pr.decls[s] = d
				}
			}
		}
	}
	for _, pkg := range p.lowered {
		if pkg.external != "" {
			continue
		}
		root := slices.Contains(roots, pkg.source)
		all := everything && !pkg.std
		for _, d := range pkg.decls {
			exported := d.Sym != nil && d.Sym.Exported && pkg.name != "main"
			isMain := d.Sym != nil && d.Sym.Name == "main" && pkg.name == "main"
			effect := d.Func == nil && !d.Pure
			if all || root && (exported || isMain) || effect {
				pr.roots = append(pr.roots, d)
				pr.decl(d)
			}
		}
		pr.visit(pkg.initRefs)
		if all {
			for _, ti := range pkg.types {
				if ti.Typed || len(ti.Forwarders) > 0 {
					pr.keepClass(ti)
					for _, f := range ti.Forwarders {
						pr.forwarder(ti, f)
					}
				}
			}
		}
	}
	// Calling a method through an interface needs that method on every type that
	// is stored in one, which can make more code reachable.
	for changed := true; changed; {
		changed = false
		for _, pkg := range p.lowered {
			for _, ti := range pkg.types {
				if !pr.converted[ti] || ti.External {
					continue
				}
				if ti.Struct == nil {
					pr.keepClass(ti)
				}
				for _, f := range ti.Forwarders {
					if pr.methods[f.Name] && !f.Keep {
						pr.keepClass(ti)
						pr.forwarder(ti, f)
						changed = true
					}
				}
			}
		}
	}
	return pr
}

type pruner struct {
	*program
	roots     []*ir.Decl // what is kept even if nothing uses it
	decls     map[*ir.Sym]*ir.Decl
	classes   map[*ir.Sym]*ir.TypeInfo
	live      map[any]bool // *ir.Decl, *ir.Codec, or the Fresh function of one
	methods   map[string]bool
	converted map[*ir.TypeInfo]bool
	crossRef  map[*ir.Sym]bool
	asked     map[string]map[ir.Method]token.Pos // what checks for interfaces look for, by name
	clashes   map[string][]string                // signatures that need a marker, by name
	marked    map[string]bool                    // those that a type has
	copies    []*ir.Copy
	equals    []*ir.Equal
	polyfills map[string]map[string]bool
}

// codecFunc returns the version of a live codec that the program needs.
func (pr *pruner) codecFunc(c *ir.Codec) *ir.Func {
	if c.Fresh != nil && pr.live[c.Fresh] {
		return c.Fresh
	}
	return c.Decl.Func
}

func (pr *pruner) decl(d *ir.Decl) {
	if d == nil || pr.live[d] {
		return
	}
	pr.live[d] = true
	pr.visit(d.FindRefs())
}

func (pr *pruner) keepClass(ti *ir.TypeInfo) {
	if !ti.External && ti.Sym != nil {
		ti.Emit = true
	}
}

func (pr *pruner) forwarder(ti *ir.TypeInfo, f *ir.Forwarder) {
	if !f.Keep {
		f.Keep = true
		pr.visit(f.FindRefs())
	}
}

func (p *loweredPkg) findRefs() {
	for _, body := range p.inits {
		p.initRefs = append(p.initRefs, ir.FindRefs(body)...)
	}
}

func (pr *pruner) visit(refs []any) {
	for _, n := range refs {
		switch n := n.(type) {
		case *ir.SymRef:
			if n.Sym.Kind == ir.SymClass {
				if ti := pr.classes[n.Sym]; ti != nil {
					pr.keepClass(ti)
				}
				continue
			}
			pr.decl(pr.decls[n.Sym])
		case *ir.Construct:
			if n.Type.Typed {
				pr.keepClass(n.Type)
			}
		case *ir.ToIface:
			pr.converted[n.Type] = true
			if n.Type.Typed {
				pr.keepClass(n.Type)
			}
		case *ir.TypeTest:
			if n.Type != nil {
				pr.keepClass(n.Type)
			}
			for _, m := range n.Methods {
				pr.methods[m.Name] = true
				if pr.asked[m.Name] == nil {
					pr.asked[m.Name] = map[ir.Method]token.Pos{}
				}
				if pr.asked[m.Name][m] == token.NoPos {
					pr.asked[m.Name][m] = n.Pos
				}
			}
		case *ir.IfaceCall:
			pr.methods[n.Name] = true
		case *ir.JSON:
			c := n.Codec()
			if !pr.live[c] && c.Decl != nil {
				pr.live[c] = true
				pr.visit(c.Decl.FindRefs())
			}
			if n.Fresh && c.Fresh != nil && !pr.live[c.Fresh] {
				pr.live[c.Fresh] = true
				pr.visit(ir.FindRefs(c.Fresh.Body[0]))
			}
		case *ir.Copy:
			pr.copies = append(pr.copies, n)
		case *ir.Equal:
			pr.equals = append(pr.equals, n)
		}
	}
}

// helpers finds which types need generated copy and comparison functions, now
// that it is known which are classes.
func (pr *pruner) helpers() {
	var eq func(t types.Type)
	eq = func(t types.Type) {
		s := pr.structType(t)
		if !pr.argsMatter(t, true) {
			ti := pr.typeInfo(t)
			if ti.NeedEq {
				return
			}
			ti.NeedEq = true
			s = ti.Struct
		}
		for f := range s.Fields() {
			if pr.structType(f.Type()) != nil {
				eq(f.Type())
			}
		}
	}
	for _, e := range pr.equals {
		eq(e.Of)
	}
	for _, c := range pr.copies {
		pr.markCopy(c.X, c.Type)
	}
}
