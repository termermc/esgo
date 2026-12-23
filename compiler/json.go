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
	if ti.fromJSON != nil {
		return &FromJSON{ti}
	}
	if ti.External {
		return l.unsupported(n, "decoding JSON into a type from an external package")
	}
	m, v := &Local{Name: "m"}, &Local{Name: "v"}
	f := &Func{Params: []*Local{m, v}}
	ti.fromJSON = &Decl{Sym: l.sym(ti.Sym.Pkg, ti.Sym.Name+"_fromJSON", SymFunc, false), Pos: ti.Pos, Func: f}
	for i := range ti.Struct.NumFields() {
		field := ti.Struct.Field(i)
		tag := reflect.StructTag(ti.Struct.Tag(i)).Get("json")
		name, opts, _ := strings.Cut(tag, ",")
		if tag == "-" || !field.Exported() {
			continue
		}
		if field.Embedded() && name == "" {
			l.unsupported(n, "decoding JSON into a struct with embedded fields")
			continue
		}
		if strings.Contains(opts, "string") {
			l.unsupported(n, "the string option in JSON tags")
			continue
		}
		if name == "" {
			name = field.Name()
		}
		in := &Member{X: &LocalRef{v}, Name: name}
		target := &Member{X: &LocalRef{m}, Name: field.Name()}
		f.Body = append(f.Body, &If{
			Cond: &Binary{"!=", in, &Null{}},
			Then: []Stmt{&Assign{Op: "=", Target: target, X: l.decode(in, field.Type(), n)}},
		})
	}
	f.Body = append(f.Body, &Return{&LocalRef{m}})
	return &FromJSON{ti}
}

// decode converts a parsed JSON value to type t.
func (l *lower) decode(x Expr, t types.Type, n ast.Node) Expr {
	for _, m := range []string{"UnmarshalJSON", "UnmarshalText"} {
		if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
			return l.unsupported(n, "decoding JSON with "+m)
		}
	}
	each := func(elem types.Type) *Func {
		item := &Local{Name: "x"}
		return &Func{Params: []*Local{item}, OneLine: true, Body: []Stmt{&Return{l.decode(&LocalRef{item}, elem, n)}}}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return x
	case *types.Struct:
		if l.structType(t) != nil && namedType(t) != nil {
			return &Call{Fun: l.fromJSON(t, n), Args: []Expr{l.zero(t, n), x}}
		}
	case *types.Pointer:
		if l.structType(u.Elem()) != nil && namedType(u.Elem()) != nil {
			return &Call{Fun: l.fromJSON(u.Elem(), n), Args: []Expr{l.zero(u.Elem(), n), x}}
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
				Body: []Stmt{&Return{&Array{Elems: []Expr{at("0"), l.decode(at("1"), u.Elem(), n)}}}},
			}}}
		}
		return &New{Fun: &Global{"Map"}, Args: []Expr{entries}}
	}
	return l.unsupported(n, "decoding JSON into "+l.typeName(t))
}
