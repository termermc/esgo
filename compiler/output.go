package compiler

import (
	"go/types"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// output is a generated module, and what was needed to generate it.
type output struct {
	key       string
	imports   map[string]string // package path to where it is imported from
	code      string
	sourceMap string
	polyfills map[string]bool
	uses      map[string]map[string]bool // names it uses from other packages
}

// maxOutputs limits how many versions of a module are kept. Programs with
// several entries can need different parts of a package.
const maxOutputs = 4

// output returns the package's module, generating it if anything that affects it
// changed.
func (g *gen) output(paths map[string]string, crossRefs map[string]map[string]bool) *output {
	if !g.cfg.Development {
		g.crossRefs = crossRefs[g.pkg.path]
	}
	key := g.outputKey()
	for _, o := range g.pkg.outputs {
		if o.key != key {
			continue
		}
		same := true
		for imp, from := range o.imports {
			same = same && g.importFrom(imp, paths) == from
		}
		if same {
			return o
		}
	}
	g.uses = map[string]map[string]bool{}
	o := &output{key: key, imports: map[string]string{}}
	o.code, o.sourceMap = g.module(paths)
	o.polyfills, o.uses = g.polyfills, g.uses
	for imp := range g.imports {
		o.imports[imp] = g.importFrom(imp, paths)
	}
	g.pkg.outputs = append([]*output{o}, g.pkg.outputs[:min(len(g.pkg.outputs), maxOutputs-1)]...)
	return o
}

// importFrom returns the import specifier for another package's module.
func (g *gen) importFrom(imp string, paths map[string]string) string {
	if s := g.sources[imp]; s.external != "" {
		return s.external
	}
	return relative(g.path, paths[imp])
}

// outputKey describes everything that affects a module, apart from where it
// imports other modules from. That is the package itself, the results of
// whole-program analysis, and the types it uses.
func (g *gen) outputKey() string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(g.pkg.id) + " " + g.path + " ")
	for _, d := range g.pkg.decls {
		b.WriteByte(bit(g.pruner.live[d]))
	}
	if g.pkg.typeRefs == nil {
		g.pkg.typeRefs = g.findTypes()
	}
	for _, ti := range slices.Concat(g.pkg.types, g.pkg.typeRefs) {
		b.WriteString(g.typeState(ti))
	}
	for _, ti := range g.pkg.types {
		if g.pruner.live[ti] {
			for _, t := range g.typesIn(ti.fromJSON.findRefs()) {
				b.WriteString(g.typeState(t))
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(g.crossRefs)) {
		b.WriteString(" " + name)
	}
	return hash(b.String())
}

func bit(b bool) byte {
	if b {
		return '1'
	}
	return '0'
}

// findTypes returns the types that a package's code refers to.
func (g *gen) findTypes() []*TypeInfo {
	refs := slices.Clone(g.pkg.initRefs)
	for _, d := range g.pkg.decls {
		refs = append(refs, d.findRefs()...)
	}
	for _, ti := range g.pkg.types {
		for _, f := range ti.Forwarders {
			refs = append(refs, f.findRefs()...)
		}
	}
	return g.typesIn(refs)
}

func (g *gen) typesIn(refs []any) []*TypeInfo {
	out := []*TypeInfo{}
	seen := map[*TypeInfo]bool{}
	add := func(ti *TypeInfo) {
		if ti != nil && !seen[ti] {
			seen[ti] = true
			out = append(out, ti)
		}
	}
	for _, n := range refs {
		switch n := n.(type) {
		case *Construct:
			add(n.Type)
		case *ToIface:
			add(n.Type)
		case *TypeTest:
			add(n.Type)
		case *FromJSON:
			add(n.Type)
		case *Equal:
			add(n.Type)
		case *Copy:
			add(g.structIn(n.Type))
		}
	}
	return out
}

// structIn describes the struct that a value of type t is, or that an array of
// type t holds.
func (p *Program) structIn(t types.Type) *TypeInfo {
	for typeParam(t) == nil {
		a, ok := t.Underlying().(*types.Array)
		if !ok {
			break
		}
		t = a.Elem()
	}
	if p.structType(t) == nil {
		return nil
	}
	return p.typeInfo(t)
}

// typeState describes what generated code can depend on about a type, including
// the structs inside it.
func (g *gen) typeState(ti *TypeInfo) string {
	if s, ok := g.states[ti]; ok {
		return s
	}
	var b strings.Builder
	b.WriteString(ti.shape)
	for _, flag := range []bool{ti.emit, ti.needCopy, ti.needEq, ti.Typed, ti.Ref, ti.PtrForm, ti.External, g.pruner.live[ti]} {
		b.WriteByte(bit(flag))
	}
	for _, f := range ti.Forwarders {
		b.WriteByte(bit(f.keep))
	}
	if ti.Struct != nil {
		for f := range ti.Struct.Fields() {
			if nested := g.structIn(f.Type()); nested != nil {
				b.WriteString(g.typeState(nested))
			}
		}
	}
	s := hash(b.String())
	g.states[ti] = s
	return s
}
