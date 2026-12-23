package compiler

import (
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// structCodec returns a reference to the function that decodes or encodes a named
// struct type, creating it if needed.
func (l *lower) structCodec(t types.Type, encode bool, n ast.Node) ir.Expr {
	root := &ir.Codec{}
	x := l.codec(root, t, encode, n)
	l.reportCodec(root, encode, n)
	return x
}

// encoder returns a function that converts a value of any type to one for
// JSON.stringify.
func (l *lower) encoder(t types.Type, n ast.Node) ir.Expr {
	root := &ir.Codec{}
	x := &ir.Local{Name: "x"}
	result := l.encode(root, &ir.LocalRef{Local: x}, t, n, true)
	l.reportCodec(root, true, n)
	if call, ok := result.(*ir.Call); ok && len(call.Args) == 1 {
		if arg, ok := call.Args[0].(*ir.LocalRef); ok && arg.Local == x {
			return call.Fun
		}
	}
	return &ir.Func{Params: []*ir.Local{x}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: result}}}
}

// reportCodec reports why a codec cannot work. The codecs it uses could have been
// created for another package, so every use must report their problems.
func (l *lower) reportCodec(c *ir.Codec, encode bool, n ast.Node) {
	seen := map[*ir.Codec]bool{}
	var report func(c *ir.Codec)
	report = func(c *ir.Codec) {
		if seen[c] {
			return
		}
		seen[c] = true
		for _, what := range c.Problems {
			l.unsupported(n, what)
		}
		for _, dep := range c.Deps {
			report((&ir.JSON{Type: dep, Encode: encode}).Codec())
		}
	}
	report(c)
}

// codec returns a reference to the codec of a named struct type, for use by the
// codec user.
func (l *lower) codec(user *ir.Codec, t types.Type, encode bool, n ast.Node) ir.Expr {
	ti := l.typeInfo(t)
	user.Deps = append(user.Deps, ti)
	ref := &ir.JSON{Type: ti, Encode: encode}
	c := ref.Codec()
	// Codecs of this package's types are from an earlier pass unless they were
	// created in this one, maybe before the type's declaration.
	if c.Decl != nil && (ti.Sym.Pkg != l.src.path || c.CreatedIn == l.pkg) {
		return ref
	}
	c.Problems, c.Deps = nil, nil
	if ti.External {
		return c.Problem("using JSON with a type from an external package")
	}
	c.CreatedIn = l.pkg
	name := ti.Sym.Name + "_fromJSON"
	if encode {
		name = ti.Sym.Name + "_toJSON"
	}
	// It is set before the body exists, because the type can contain itself.
	c.Decl = &ir.Decl{Sym: l.sym(ti.Sym.Pkg, name, ir.SymFunc, false), Pos: ti.Pos}
	if encode {
		x := &ir.Local{Name: "x"}
		c.Decl.Func = &ir.Func{Params: []*ir.Local{x}}
		c.Decl.Func.Body = []ir.Stmt{&ir.Return{X: l.encodeFields(c, &ir.LocalRef{Local: x}, ti.Struct, n)}}
	} else {
		c.Decl.Func = l.decodeFields(c, ti.Struct, n)
	}
	return ref
}

// jsonField is a struct field that JSON has too.
type jsonField struct {
	*types.Var
	key  string
	opts []string
}

// jsonFields returns the fields of a struct that JSON has too.
func jsonFields(c *ir.Codec, s *types.Struct) []jsonField {
	var out []jsonField
	for i := range s.NumFields() {
		field := s.Field(i)
		tag := reflect.StructTag(s.Tag(i)).Get("json")
		key, opts, _ := strings.Cut(tag, ",")
		if tag == "-" {
			continue
		}
		if field.Embedded() && key == "" {
			c.Problem("using JSON with a struct that has embedded fields")
			continue
		}
		if !field.Exported() {
			continue
		}
		f := jsonField{field, key, strings.Split(opts, ",")}
		if key == "" {
			f.key = field.Name()
		}
		if slices.Contains(f.opts, "string") {
			c.Problem("the string option in JSON tags")
			continue
		}
		out = append(out, f)
	}
	return out
}

func (l *lower) decodeFields(c *ir.Codec, s *types.Struct, n ast.Node) *ir.Func {
	m, v := &ir.Local{Name: "m"}, &ir.Local{Name: "v"}
	f := &ir.Func{Params: []*ir.Local{m, v}}
	for _, field := range jsonFields(c, s) {
		in := &ir.Member{X: &ir.LocalRef{Local: v}, Name: field.key}
		target := &ir.Member{X: &ir.LocalRef{Local: m}, Name: field.Name()}
		f.Body = append(f.Body, &ir.If{
			Cond: &ir.Binary{Op: "!=", X: in, Y: &ir.Null{}},
			Then: []ir.Stmt{&ir.Assign{Op: "=", Target: target, X: l.decode(c, in, field.Type(), n)}},
		})
	}
	f.Body = append(f.Body, &ir.Return{X: &ir.LocalRef{Local: m}})
	return f
}

// decode converts a parsed JSON value to type t, for the codec c.
func (l *lower) decode(c *ir.Codec, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	for _, m := range []string{"UnmarshalJSON", "UnmarshalText"} {
		if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
			return c.Problem("decoding JSON with " + m)
		}
	}
	each := func(elem types.Type) *ir.Func {
		item := &ir.Local{Name: "x"}
		return &ir.Func{Params: []*ir.Local{item}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: l.decode(c, &ir.LocalRef{Local: item}, elem, n)}}}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return x
	case *types.Struct:
		if l.structType(t) != nil && namedType(t) != nil {
			return &ir.Call{Fun: l.codec(c, t, false, n), Args: []ir.Expr{l.zero(t, n), x}}
		}
	case *types.Pointer:
		if l.structType(u.Elem()) != nil && namedType(u.Elem()) != nil {
			return &ir.Call{Fun: l.codec(c, u.Elem(), false, n), Args: []ir.Expr{l.zero(u.Elem(), n), x}}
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
				Body: []ir.Stmt{&ir.Return{X: &ir.Array{Elems: []ir.Expr{at("0"), l.decode(c, at("1"), u.Elem(), n)}}}},
			}}}
		}
		return &ir.NewExpr{Fun: &ir.Global{Name: "Map"}, Args: []ir.Expr{entries}}
	}
	return c.Problem("decoding JSON into " + l.typeName(t))
}

// encodeFields makes a plain object from the struct x. JSON.stringify leaves out
// properties that are undefined.
func (l *lower) encodeFields(c *ir.Codec, x ir.Expr, s *types.Struct, n ast.Node) ir.Expr {
	out := &ir.Object{}
	for _, field := range jsonFields(c, s) {
		t := field.Type()
		in := &ir.Member{X: x, Name: field.Name()}
		v := l.encode(c, in, t, n, false)
		size := func(name string) ir.Expr {
			return &ir.Cond{Test: &ir.Binary{Op: ">", X: &ir.Member{X: in, Name: name}, Y: &ir.Lit{Text: "0"}}, A: v, B: &ir.Undefined{}}
		}
		empty, zero := slices.Contains(field.opts, "omitempty"), slices.Contains(field.opts, "omitzero")
		if empty || zero {
			switch u := t.Underlying().(type) {
			case *types.Basic:
				v = &ir.Binary{Op: "||", X: v, Y: &ir.Undefined{}}
			case *types.Pointer:
				v = &ir.Binary{Op: "??", X: v, Y: &ir.Undefined{}}
			case *types.Map:
				if empty {
					// This also leaves out a nil map, since undefined > 0 is false.
					v = &ir.Cond{Test: &ir.Binary{Op: ">", X: &ir.Member{X: in, Name: "size", Optional: true}, Y: &ir.Lit{Text: "0"}}, A: v, B: &ir.Undefined{}}
				} else {
					v = &ir.Binary{Op: "??", X: v, Y: &ir.Undefined{}}
				}
			case *types.Slice:
				if zero && !empty {
					// Whether a slice is nil is not known.
					v = c.Problem("the omitzero option for a slice in JSON tags")
				} else {
					v = size("length")
				}
			case *types.Array:
				if zero {
					v = c.Problem("the omitzero option for an array in JSON tags")
				} else if u.Len() == 0 {
					v = &ir.Undefined{}
				}
			default:
				if zero {
					v = c.Problem("the omitzero option for a struct in JSON tags")
				}
			}
			if zero {
				if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, "IsZero"); obj != nil {
					v = c.Problem("encoding JSON with IsZero")
				}
			}
		}
		out.Props = append(out.Props, ir.Prop{Name: field.key, Value: v})
	}
	return out
}

// encode converts x, of type t, to a value for JSON.stringify. x can be used more
// than once. If generic is set, t can contain type parameters of the function that
// is being lowered.
func (l *lower) encode(c *ir.Codec, x ir.Expr, t types.Type, n ast.Node, generic bool) ir.Expr {
	if tp := typeParam(t); tp != nil {
		if !generic {
			return c.Problem("encoding a generic struct as JSON")
		}
		return &ir.Call{Fun: l.hiddenLocal(tp, "encode", ""), Args: []ir.Expr{x}}
	}
	hasMethod := func(t types.Type) string {
		for _, m := range []string{"MarshalJSON", "MarshalText"} {
			if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
				return m
			}
		}
		return ""
	}
	if m := hasMethod(t); m != "" {
		return c.Problem("encoding JSON with " + m)
	}
	orNull := func(v ir.Expr) ir.Expr {
		return &ir.Cond{Test: &ir.Binary{Op: "==", X: x, Y: &ir.Null{}}, A: &ir.Null{}, B: v}
	}
	// each applies the conversion of a type to the items of a list.
	each := func(list ir.Expr, elem types.Type) ir.Expr {
		item := &ir.Local{Name: "x"}
		ref := &ir.LocalRef{Local: item}
		v := l.encode(c, ref, elem, n, generic)
		if v == ir.Expr(ref) {
			return list
		}
		return &ir.Call{Fun: &ir.Member{X: list, Name: "map"}, Args: []ir.Expr{&ir.Func{Params: []*ir.Local{item}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: v}}}}}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsFloat != 0:
			return &ir.Call{Fun: &ir.Polyfill{Name: "finite"}, Args: []ir.Expr{x}}
		case u.Info()&(types.IsInteger|types.IsString|types.IsBoolean) != 0:
			return x
		}
	case *types.Struct:
		if l.structType(t) == nil {
			break
		}
		if namedType(t) == nil {
			return l.encodeFields(c, x, u, n)
		}
		return &ir.Call{Fun: l.codec(c, t, true, n), Args: []ir.Expr{x}}
	case *types.Pointer:
		return orNull(l.encode(c, l.deref(x, u.Elem()), u.Elem(), n, generic))
	case *types.Slice:
		if !isByte(u.Elem()) {
			return each(x, u.Elem())
		}
	case *types.Array:
		return each(x, u.Elem())
	case *types.Map:
		k, ok := u.Key().Underlying().(*types.Basic)
		if !ok || typeParam(u.Key()) != nil || k.Info()&(types.IsInteger|types.IsString) == 0 {
			break
		}
		if m := hasMethod(u.Key()); m != "" {
			return c.Problem("encoding JSON with " + m)
		}
		kv := &ir.Local{Name: "e"}
		at := func(i string) ir.Expr { return &ir.Index{X: &ir.LocalRef{Local: kv}, I: &ir.Lit{Text: i}} }
		value := at("1")
		entries := x
		if v := l.encode(c, value, u.Elem(), n, generic); v != value {
			entries = &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Array"}, Name: "from"}, Args: []ir.Expr{x, &ir.Func{
				Params: []*ir.Local{kv}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: &ir.Array{Elems: []ir.Expr{at("0"), v}}}},
			}}}
		}
		return orNull(&ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Object"}, Name: "fromEntries"}, Args: []ir.Expr{entries}})
	case *types.Interface:
		return c.Problem("encoding an interface as JSON (use a struct instead)")
	}
	return c.Problem("encoding " + l.typeName(t) + " as JSON")
}
