package compiler

import (
	"go/ast"
	"go/types"
	"reflect"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// fromJSON returns a reference to the function that decodes JSON into a struct
// type, creating it if needed.
func (l *lower) fromJSON(t types.Type, n ast.Node) ir.Expr {
	ti := l.typeInfo(t)
	x := l.decoder(ti, t, n)
	// The decoder could have been created for another package, so every use must
	// report why it cannot work.
	seen := map[*ir.TypeInfo]bool{}
	var report func(ti *ir.TypeInfo)
	report = func(ti *ir.TypeInfo) {
		if seen[ti] {
			return
		}
		seen[ti] = true
		for _, what := range ti.JSONProblems {
			l.unsupported(n, what)
		}
		for _, dep := range ti.JSONDeps {
			report(dep)
		}
	}
	report(ti)
	return x
}

func (l *lower) decoder(ti *ir.TypeInfo, t types.Type, n ast.Node) ir.Expr {
	// Decoders of this package's types are from an earlier pass unless they were
	// created in this one, maybe before the type's declaration.
	if ti.FromJSON != nil && (ti.Sym.Pkg != l.src.path || ti.DecodedIn == l.pkg) {
		return &ir.FromJSON{Type: ti}
	}
	if ti.External {
		ti.JSONProblems = []string{"decoding JSON into a type from an external package"}
		return &ir.Undefined{}
	}
	ti.JSONProblems, ti.JSONDeps = nil, nil
	m, v := &ir.Local{Name: "m"}, &ir.Local{Name: "v"}
	f := &ir.Func{Params: []*ir.Local{m, v}}
	ti.DecodedIn = l.pkg
	ti.FromJSON = &ir.Decl{Sym: l.sym(ti.Sym.Pkg, ti.Sym.Name+"_fromJSON", ir.SymFunc, false), Pos: ti.Pos, Func: f}
	for i := range ti.Struct.NumFields() {
		field := ti.Struct.Field(i)
		tag := reflect.StructTag(ti.Struct.Tag(i)).Get("json")
		name, opts, _ := strings.Cut(tag, ",")
		if tag == "-" || !field.Exported() {
			continue
		}
		if field.Embedded() && name == "" {
			ti.JSONProblem("decoding JSON into a struct with embedded fields")
			continue
		}
		if strings.Contains(opts, "string") {
			ti.JSONProblem("the string option in JSON tags")
			continue
		}
		if name == "" {
			name = field.Name()
		}
		in := &ir.Member{X: &ir.LocalRef{Local: v}, Name: name}
		target := &ir.Member{X: &ir.LocalRef{Local: m}, Name: field.Name()}
		f.Body = append(f.Body, &ir.If{
			Cond: &ir.Binary{Op: "!=", X: in, Y: &ir.Null{}},
			Then: []ir.Stmt{&ir.Assign{Op: "=", Target: target, X: l.decode(ti, in, field.Type(), n)}},
		})
	}
	f.Body = append(f.Body, &ir.Return{X: &ir.LocalRef{Local: m}})
	return &ir.FromJSON{Type: ti}
}

// decode converts a parsed JSON value to type t, for the decoder of ti.
func (l *lower) decode(ti *ir.TypeInfo, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	for _, m := range []string{"UnmarshalJSON", "UnmarshalText"} {
		if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
			return ti.JSONProblem("decoding JSON with " + m)
		}
	}
	nested := func(t types.Type) ir.Expr {
		dep := l.typeInfo(t)
		ti.JSONDeps = append(ti.JSONDeps, dep)
		return l.decoder(dep, t, n)
	}
	each := func(elem types.Type) *ir.Func {
		item := &ir.Local{Name: "x"}
		return &ir.Func{Params: []*ir.Local{item}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: l.decode(ti, &ir.LocalRef{Local: item}, elem, n)}}}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return x
	case *types.Struct:
		if l.structType(t) != nil && namedType(t) != nil {
			return &ir.Call{Fun: nested(t), Args: []ir.Expr{l.zero(t, n), x}}
		}
	case *types.Pointer:
		if l.structType(u.Elem()) != nil && namedType(u.Elem()) != nil {
			return &ir.Call{Fun: nested(u.Elem()), Args: []ir.Expr{l.zero(u.Elem(), n), x}}
		}
	case *types.Slice:
		if isByte(u.Elem()) {
			break
		}
		if _, ok := u.Elem().Underlying().(*types.Basic); ok {
			return x
		}
		return &ir.Call{Fun: &ir.Member{X: x, Name: "map"}, Args: []ir.Expr{each(u.Elem())}}
	case *types.Map:
		if !isString(u.Key()) {
			break
		}
		var entries ir.Expr = &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Object"}, Name: "entries"}, Args: []ir.Expr{x}}
		if _, ok := u.Elem().Underlying().(*types.Basic); !ok {
			kv := &ir.Local{Name: "e"}
			at := func(i string) ir.Expr { return &ir.Index{X: &ir.LocalRef{Local: kv}, I: &ir.Lit{Text: i}} }
			entries = &ir.Call{Fun: &ir.Member{X: entries, Name: "map"}, Args: []ir.Expr{&ir.Func{
				Params: []*ir.Local{kv}, OneLine: true,
				Body: []ir.Stmt{&ir.Return{X: &ir.Array{Elems: []ir.Expr{at("0"), l.decode(ti, at("1"), u.Elem(), n)}}}},
			}}}
		}
		return &ir.NewExpr{Fun: &ir.Global{Name: "Map"}, Args: []ir.Expr{entries}}
	}
	return ti.JSONProblem("decoding JSON into " + l.typeName(t))
}
