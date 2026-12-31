package compiler

import (
	"fmt"
	"go/types"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// output is a generated module, and what was needed to generate it.
type output struct {
	key       string
	imports   map[string]string // package path to where it is imported from
	file      File
	polyfills map[string]bool
	uses      map[string]map[string]bool // names it uses from other packages
}

// maxOutputs limits how many versions of a module are kept. Programs with
// several entries can need different parts of a package.
const maxOutputs = 4

// output returns the package's module, generating it if anything that affects it
// changed.
func (g *gen) output(paths map[string]string, crossRefs map[string]map[string]bool) (*output, error) {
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
			return o, nil
		}
	}
	g.uses = map[string]map[string]bool{}
	o := &output{key: key, imports: map[string]string{}}
	o.file = g.module(paths)
	o.polyfills, o.uses = g.polyfills, g.uses
	for imp := range g.imports {
		o.imports[imp] = g.importFrom(imp, paths)
	}
	if err := g.finish(&o.file); err != nil {
		return nil, err
	}
	g.pkg.outputs = append([]*output{o}, g.pkg.outputs[:min(len(g.pkg.outputs), maxOutputs-1)]...)
	return o, nil
}

// finish lets Config.Output change a module.
func (p *program) finish(f *File) error {
	if p.cfg.Output != nil {
		if err := p.cfg.Output(f); err != nil {
			return fmt.Errorf("esgo: output of %s: %w", f.Path, err)
		}
	}
	if f.SourceMap != "" {
		f.Code += "//# sourceMappingURL=" + path.Base(f.Path) + ".map\n"
	}
	return nil
}

// polyfillModule returns the polyfill file, which is kept like other modules.
func (p *program) polyfillModule(used map[string]bool) (File, error) {
	key := strings.Join(slices.Sorted(maps.Keys(used)), " ")
	if f, ok := p.polyfillFiles[key]; ok {
		return f, nil
	}
	f := File{Path: p.polyfillPath()}
	f.Code, f.Decls = polyfillFile(used, p.cfg.Development)
	if err := p.finish(&f); err != nil {
		return File{}, err
	}
	if len(p.polyfillFiles) >= maxOutputs {
		p.polyfillFiles = map[string]File{}
	}
	p.polyfillFiles[key] = f
	return f, nil
}

// loadFrom returns the path for import().
func (g *gen) loadFrom(imp string) string {
	if g.chunk != nil && g.sources[imp].external == "" {
		return "./" + g.bundle.units[imp].chunk.file
	}
	return g.importFrom(imp, g.paths)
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
	for _, t := range g.pkg.tests {
		for _, m := range t.Methods {
			b.WriteByte(bit(g.pruner.clash(m)))
			b.WriteByte(bit(g.pruner.marked[m.Sig]))
		}
	}
	for _, ti := range slices.Concat(g.pkg.types, g.pkg.typeRefs) {
		b.WriteString(g.typeState(ti))
	}
	for _, ti := range g.pkg.types {
		for _, c := range ti.Codecs() {
			if g.pruner.live[c] {
				for _, t := range g.typesIn(ir.FindRefs(g.pruner.codecFunc(c))) {
					b.WriteString(g.typeState(t))
				}
			}
		}
	}
	for _, imp := range g.effectImports() {
		b.WriteString(" " + imp)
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

// findTypes returns the types that a package's code refers to, and notes its checks
// for interfaces.
func (g *gen) findTypes() []*ir.TypeInfo {
	refs := slices.Clone(g.pkg.initRefs)
	for _, d := range g.pkg.decls {
		refs = append(refs, d.FindRefs()...)
	}
	for _, ti := range g.pkg.types {
		for _, f := range ti.Forwarders {
			refs = append(refs, f.FindRefs()...)
		}
	}
	for _, n := range refs {
		if t, ok := n.(*ir.TypeTest); ok && len(t.Methods) > 0 {
			g.pkg.tests = append(g.pkg.tests, t)
		}
	}
	return g.typesIn(refs)
}

func (g *gen) typesIn(refs []any) []*ir.TypeInfo {
	out := []*ir.TypeInfo{}
	seen := map[*ir.TypeInfo]bool{}
	add := func(ti *ir.TypeInfo) {
		if ti != nil && !seen[ti] {
			seen[ti] = true
			out = append(out, ti)
		}
	}
	for _, n := range refs {
		switch n := n.(type) {
		case *ir.Construct:
			add(n.Type)
		case *ir.ToIface:
			add(n.Type)
		case *ir.TypeTest:
			add(n.Type)
		case *ir.JSON:
			add(n.Type)
		case *ir.Equal:
			for _, ti := range g.structsIn(n.Of) {
				add(ti)
			}
		case *ir.Append:
			add(n.Owner)
		case *ir.Copy:
			for _, ti := range g.structsIn(n.Type) {
				add(ti)
			}
		}
	}
	return out
}

// structIn describes the struct that a value of type t is, or that an array of
// type t holds.
func (p *program) structIn(t types.Type) *ir.TypeInfo {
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

// structsIn is like structIn, but for a generic struct, it includes those that are in it
// because of its type arguments.
func (p *program) structsIn(t types.Type) []*ir.TypeInfo {
	for typeParam(t) == nil {
		a, ok := t.Underlying().(*types.Array)
		if !ok {
			break
		}
		t = a.Elem()
	}
	ti := p.structIn(t)
	if ti == nil {
		return nil
	}
	out := []*ir.TypeInfo{ti}
	if n := namedType(t); n != nil && n.TypeArgs().Len() > 0 {
		for f := range p.structType(t).Fields() {
			out = append(out, p.structsIn(f.Type())...)
		}
	}
	return out
}

// typeState describes what generated code can depend on about a type, including
// the structs inside it.
func (g *gen) typeState(ti *ir.TypeInfo) string {
	if s, ok := g.states[ti]; ok {
		return s
	}
	var b strings.Builder
	b.WriteString(ti.Shape)
	for _, flag := range []bool{ti.Emit, ti.NeedCopy, ti.Copied, ti.NeedEq, ti.Typed, ti.Ref, ti.PtrForm, ti.External} {
		b.WriteByte(bit(flag))
	}
	for _, c := range ti.Codecs() {
		b.WriteByte(bit(g.pruner.live[c]))
		b.WriteByte(bit(c.Fresh != nil && g.pruner.live[c.Fresh]))
	}
	for _, f := range ti.Forwarders {
		b.WriteByte(bit(f.Keep))
		if f.Keep {
			b.WriteString(strings.Join(g.pruner.markers(f), " "))
		}
	}
	if ti.Struct != nil {
		for f := range ti.Struct.Fields() {
			for _, nested := range g.structsIn(f.Type()) {
				b.WriteString(g.typeState(nested))
			}
		}
	}
	s := hash(b.String())
	g.states[ti] = s
	return s
}
