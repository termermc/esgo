package compiler

import "slices"

// prune finds what the program needs. In production, everything else is left out.
// Development builds keep everything, so that a package's output does not depend
// on the packages that import it.
func (p *Program) prune(roots []*source) {
	pr := &pruner{
		Program: p, decls: map[*Sym]*irDecl{}, classes: map[*Sym]*TypeInfo{}, live: map[any]bool{}, methods: map[string]bool{},
		converted: map[*TypeInfo]bool{}, crossRef: map[*Sym]bool{}, polyfills: map[string]map[string]bool{},
	}
	p.pruner = pr
	for _, ti := range p.types {
		// Forget the results of the last build.
		ti.emit, ti.needCopy, ti.needEq = false, false, false
		for _, f := range ti.Forwarders {
			f.keep = false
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
		all := p.cfg.Development && !pkg.std
		for _, d := range pkg.decls {
			exported := d.Sym != nil && d.Sym.Exported && pkg.name != "main"
			isMain := d.Sym != nil && d.Sym.Name == "main" && pkg.name == "main"
			effect := d.Func == nil && !d.Pure
			if all || root && (exported || isMain) || effect {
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
					if pr.methods[f.Key] && !f.keep {
						pr.keepClass(ti)
						pr.forwarder(ti, f)
						changed = true
					}
				}
			}
		}
	}
	pr.helpers()
}

type pruner struct {
	*Program
	decls     map[*Sym]*irDecl
	classes   map[*Sym]*TypeInfo
	live      map[any]bool // *irDecl, or *TypeInfo with a decoder
	methods   map[string]bool
	converted map[*TypeInfo]bool
	crossRef  map[*Sym]bool
	copies    []*Copy
	equals    []*Equal
	polyfills map[string]map[string]bool
}

func (pr *pruner) decl(d *irDecl) {
	if d == nil || pr.live[d] {
		return
	}
	pr.live[d] = true
	pr.visit(d.findRefs())
}

func (pr *pruner) keepClass(ti *TypeInfo) {
	if !ti.External && ti.Sym != nil {
		ti.emit = true
	}
}

func (pr *pruner) forwarder(ti *TypeInfo, f *Forwarder) {
	if !f.keep {
		f.keep = true
		pr.visit(f.findRefs())
	}
}

// findRefs returns the nodes in n that matter to whole-program analysis.
func findRefs(n any) []any {
	out := []any{}
	walk(n, func(n any) bool {
		switch n.(type) {
		case *SymRef, *Construct, *ToIface, *TypeTest, *IfaceCall, *FromJSON, *Copy, *Equal:
			out = append(out, n)
		}
		return true
	})
	return out
}

func (d *irDecl) findRefs() []any {
	if d.refs == nil {
		d.refs = []any{}
		if d.Func != nil {
			d.refs = findRefs(d.Func)
		}
		d.refs = append(d.refs, findRefs(d.Init)...)
	}
	return d.refs
}

func (f *Forwarder) findRefs() []any {
	if f.refs == nil {
		f.refs = findRefs(f.Func)
	}
	return f.refs
}

func (p *loweredPkg) findRefs() {
	for _, body := range p.inits {
		p.initRefs = append(p.initRefs, findRefs(body)...)
	}
}

func (pr *pruner) visit(refs []any) {
	for _, n := range refs {
		switch n := n.(type) {
		case *SymRef:
			if n.Sym.Kind == SymClass {
				if ti := pr.classes[n.Sym]; ti != nil {
					pr.keepClass(ti)
				}
				continue
			}
			pr.decl(pr.decls[n.Sym])
		case *Construct:
			if n.Type.Typed {
				pr.keepClass(n.Type)
			}
		case *ToIface:
			pr.converted[n.Type] = true
			if n.Type.Typed {
				pr.keepClass(n.Type)
			}
		case *TypeTest:
			if n.Type != nil {
				pr.keepClass(n.Type)
			}
			for _, m := range n.Methods {
				pr.methods[m] = true
			}
		case *IfaceCall:
			pr.methods[n.Method] = true
		case *FromJSON:
			if !pr.live[n.Type] && n.Type.fromJSON != nil {
				pr.live[n.Type] = true
				pr.visit(n.Type.fromJSON.findRefs())
			}
		case *Copy:
			pr.copies = append(pr.copies, n)
		case *Equal:
			pr.equals = append(pr.equals, n)
		}
	}
}

// helpers finds which types need generated copy and comparison functions, now
// that it is known which are classes.
func (pr *pruner) helpers() {
	var eq func(ti *TypeInfo)
	eq = func(ti *TypeInfo) {
		if ti.needEq {
			return
		}
		ti.needEq = true
		for f := range ti.Struct.Fields() {
			if pr.structType(f.Type()) != nil {
				eq(pr.typeInfo(f.Type()))
			}
		}
	}
	for _, e := range pr.equals {
		eq(e.Type)
	}
	for _, c := range pr.copies {
		pr.markCopy(c.X, c.Type)
	}
}
