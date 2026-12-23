package compiler

import (
	"go/ast"
	"go/types"
	"reflect"
	"strings"
)

// fromJSON returns a reference to the function that decodes JSON into a struct
// type, creating it if needed.
func (l *lower) fromJSON(t types.Type, n ast.Node) Expr {
	ti := l.typeInfo(t)
	x := l.decoder(ti, t, n)
	// The decoder could have been created for another package, so every use must
	// report why it cannot work.
	seen := map[*TypeInfo]bool{}
	var report func(ti *TypeInfo)
	report = func(ti *TypeInfo) {
		if seen[ti] {
			return
		}
		seen[ti] = true
		for _, what := range ti.jsonProblems {
			l.unsupported(n, what)
		}
		for _, dep := range ti.jsonDeps {
			report(dep)
		}
	}
	report(ti)
	return x
}

func (l *lower) decoder(ti *TypeInfo, t types.Type, n ast.Node) Expr {
	// Decoders of this package's types are from an earlier pass unless they were
	// created in this one, maybe before the type's declaration.
	if ti.fromJSON != nil && (ti.Sym.Pkg != l.src.path || ti.decodedIn == l.pkg) {
		return &FromJSON{ti}
	}
	if ti.External {
		ti.jsonProblems = []string{"decoding JSON into a type from an external package"}
		return &Undefined{}
	}
	ti.jsonProblems, ti.jsonDeps = nil, nil
	m, v := &Local{Name: "m"}, &Local{Name: "v"}
	f := &Func{Params: []*Local{m, v}}
	ti.decodedIn = l.pkg
	ti.fromJSON = &irDecl{Sym: l.sym(ti.Sym.Pkg, ti.Sym.Name+"_fromJSON", SymFunc, false), Pos: ti.Pos, Func: f}
	for i := range ti.Struct.NumFields() {
		field := ti.Struct.Field(i)
		tag := reflect.StructTag(ti.Struct.Tag(i)).Get("json")
		name, opts, _ := strings.Cut(tag, ",")
		if tag == "-" || !field.Exported() {
			continue
		}
		if field.Embedded() && name == "" {
			ti.jsonProblem("decoding JSON into a struct with embedded fields")
			continue
		}
		if strings.Contains(opts, "string") {
			ti.jsonProblem("the string option in JSON tags")
			continue
		}
		if name == "" {
			name = field.Name()
		}
		in := &Member{X: &LocalRef{v}, Name: name}
		target := &Member{X: &LocalRef{m}, Name: field.Name()}
		f.Body = append(f.Body, &If{
			Cond: &Binary{"!=", in, &Null{}},
			Then: []Stmt{&Assign{Op: "=", Target: target, X: l.decode(ti, in, field.Type(), n)}},
		})
	}
	f.Body = append(f.Body, &Return{&LocalRef{m}})
	return &FromJSON{ti}
}

func (ti *TypeInfo) jsonProblem(what string) Expr {
	ti.jsonProblems = append(ti.jsonProblems, what)
	return &Undefined{}
}

// decode converts a parsed JSON value to type t, for the decoder of ti.
func (l *lower) decode(ti *TypeInfo, x Expr, t types.Type, n ast.Node) Expr {
	for _, m := range []string{"UnmarshalJSON", "UnmarshalText"} {
		if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
			return ti.jsonProblem("decoding JSON with " + m)
		}
	}
	nested := func(t types.Type) Expr {
		dep := l.typeInfo(t)
		ti.jsonDeps = append(ti.jsonDeps, dep)
		return l.decoder(dep, t, n)
	}
	each := func(elem types.Type) *Func {
		item := &Local{Name: "x"}
		return &Func{Params: []*Local{item}, OneLine: true, Body: []Stmt{&Return{l.decode(ti, &LocalRef{item}, elem, n)}}}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return x
	case *types.Struct:
		if l.structType(t) != nil && namedType(t) != nil {
			return &Call{Fun: nested(t), Args: []Expr{l.zero(t, n), x}}
		}
	case *types.Pointer:
		if l.structType(u.Elem()) != nil && namedType(u.Elem()) != nil {
			return &Call{Fun: nested(u.Elem()), Args: []Expr{l.zero(u.Elem(), n), x}}
		}
	case *types.Slice:
		if isByte(u.Elem()) {
			break
		}
		if _, ok := u.Elem().Underlying().(*types.Basic); ok {
			return x
		}
		return &Call{Fun: &Member{X: x, Name: "map"}, Args: []Expr{each(u.Elem())}}
	case *types.Map:
		if !isString(u.Key()) {
			break
		}
		var entries Expr = &Call{Fun: &Member{X: &Global{"Object"}, Name: "entries"}, Args: []Expr{x}}
		if _, ok := u.Elem().Underlying().(*types.Basic); !ok {
			kv := &Local{Name: "e"}
			at := func(i string) Expr { return &Index{X: &LocalRef{kv}, I: &Lit{i}} }
			entries = &Call{Fun: &Member{X: entries, Name: "map"}, Args: []Expr{&Func{
				Params: []*Local{kv}, OneLine: true,
				Body: []Stmt{&Return{&Array{Elems: []Expr{at("0"), l.decode(ti, at("1"), u.Elem(), n)}}}},
			}}}
		}
		return &NewExpr{Fun: &Global{"Map"}, Args: []Expr{entries}}
	}
	return ti.jsonProblem("decoding JSON into " + l.typeName(t))
}
