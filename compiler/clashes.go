package compiler

import (
	"go/types"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// A check for an interface type looks for methods by name. That is not enough if
// the program also has a type whose method has that name but another signature,
// which is called a clash here. The check then looks for a marker, which is an empty
// method named after the signature. This is rare, so most output has no markers.

// findClashes finds which checks need markers. It also reports async methods that
// would be called as if they were sync after a check.
func (pr *pruner) findClashes() {
	pr.clashes, pr.marked = map[string][]string{}, map[string]bool{}
	// Errors from JavaScript have no markers, and neither do the types of external
	// packages.
	unmarked := map[string]bool{"Error() string": true}
	for _, pkg := range pr.lowered {
		for _, ti := range pkg.types {
			if !pr.converted[ti] {
				continue
			}
			for _, f := range ti.Forwarders {
				if !f.Keep && !ti.External {
					continue
				}
				for m, pos := range pr.asked[f.Name] {
					switch {
					case !m.Same(f.Method):
						if !slices.Contains(pr.clashes[m.Name], m.Sig) {
							pr.clashes[m.Name] = append(pr.clashes[m.Name], m.Sig)
						}
					case f.Async && !m.Async:
						pr.errorf(pos, "async method %s.%s.%s could be called after this check, which expects it to be sync; add //js:async to the interface's method", ti.Named.Obj().Pkg().Name(), ti.Named.Obj().Name(), f.Name)
					case ti.External:
						unmarked[m.Sig] = true
					default:
						pr.marked[m.Sig] = true
					}
				}
			}
		}
	}
	for name, sigs := range pr.clashes {
		sigs = slices.DeleteFunc(sigs, func(sig string) bool { return unmarked[sig] })
		slices.Sort(sigs)
		pr.clashes[name] = sigs
	}
}

// clash reports whether a check for a method needs its marker.
func (pr *pruner) clash(m ir.Method) bool { return slices.Contains(pr.clashes[m.Name], m.Sig) }

// never reports whether a condition is false because no type has the marker that it
// looks for. Only production builds leave out such code.
func (g *gen) never(cond ir.Expr) bool {
	if g.cfg.Development {
		return false
	}
	switch e := cond.(type) {
	case *ir.TypeTest:
		return slices.ContainsFunc(e.Methods, func(m ir.Method) bool { return g.pruner.clash(m) && !g.pruner.marked[m.Sig] })
	case *ir.Binary:
		return e.Op == "&&" && g.never(e.X)
	}
	return false
}

// markers returns the markers that go with a method. If its signature depends on a
// type parameter, it could be any of them.
func (pr *pruner) markers(f *ir.Forwarder) []string {
	var out []string
	for _, sig := range pr.clashes[f.Name] {
		if f.Same(ir.Method{Sig: sig}) {
			out = append(out, sig)
		}
	}
	return out
}

// methodSig returns the text for ir.Method.Sig.
func methodSig(fn *types.Func, sig *types.Signature) string {
	var b strings.Builder
	if !fn.Exported() {
		b.WriteString(fn.Pkg().Path() + ".")
	}
	b.WriteString(fn.Name())
	if !writeSig(&b, sig) {
		return ""
	}
	return b.String()
}

// writeSig writes the parameters and results of a function. It reports whether they
// do not depend on type parameters.
func writeSig(b *strings.Builder, sig *types.Signature) bool {
	list := func(tuple *types.Tuple, variadic bool) bool {
		b.WriteByte('(')
		for i := range tuple.Len() {
			if i > 0 {
				b.WriteString(", ")
			}
			t := tuple.At(i).Type()
			if s, ok := t.(*types.Slice); ok && variadic && i == tuple.Len()-1 {
				b.WriteString("...")
				t = s.Elem()
			}
			if !writeType(b, t) {
				return false
			}
		}
		b.WriteByte(')')
		return true
	}
	if !list(sig.Params(), sig.Variadic()) {
		return false
	}
	switch sig.Results().Len() {
	case 0:
		return true
	case 1:
		b.WriteByte(' ')
		return writeType(b, sig.Results().At(0).Type())
	}
	b.WriteByte(' ')
	return list(sig.Results(), false)
}

// writeType writes a type in a signature. Unlike types.TypeString, the result is the
// same for identical types, such as byte and uint8. Unnamed structs and interfaces
// are not told apart.
func writeType(b *strings.Builder, t types.Type) bool {
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		return false
	case *types.Named:
		if pkg := t.Obj().Pkg(); pkg != nil {
			b.WriteString(pkg.Path() + ".")
		}
		b.WriteString(t.Obj().Name())
		for i, arg := range slices.Collect(t.TypeArgs().Types()) {
			b.WriteByte("[,"[min(i, 1)])
			if !writeType(b, arg) {
				return false
			}
		}
		if t.TypeArgs().Len() > 0 {
			b.WriteByte(']')
		}
	case *types.Basic:
		if t.Kind() == types.UnsafePointer {
			b.WriteString("unsafe.Pointer")
		} else {
			b.WriteString(types.Typ[t.Kind()].Name())
		}
	case *types.Pointer:
		b.WriteByte('*')
		return writeType(b, t.Elem())
	case *types.Slice:
		b.WriteString("[]")
		return writeType(b, t.Elem())
	case *types.Array:
		b.WriteString("[" + itoa(int(t.Len())) + "]")
		return writeType(b, t.Elem())
	case *types.Map:
		b.WriteString("map[")
		if !writeType(b, t.Key()) {
			return false
		}
		b.WriteByte(']')
		return writeType(b, t.Elem())
	case *types.Chan:
		b.WriteString([]string{"chan ", "chan<- ", "<-chan "}[t.Dir()] + "(")
		if !writeType(b, t.Elem()) {
			return false
		}
		b.WriteByte(')')
	case *types.Signature:
		b.WriteString("func")
		return writeSig(b, t)
	case *types.Struct:
		b.WriteString("struct")
	case *types.Interface:
		if t.Empty() {
			b.WriteString("any")
		} else {
			b.WriteString("interface")
		}
	}
	return true
}
