package compiler

import (
	"go/ast"
	"go/types"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

const jsonPath = "encoding/json"

// decoder returns a function that converts parsed JSON to a value of any type. Its first
// parameter is the old value, which the result can contain, as in Go.
func (l *lower) decoder(t types.Type, v1 bool, n ast.Node) ir.Expr {
	root := &ir.Codec{V1: v1}
	defer l.reportCodec(root, false, n)
	if s := l.structType(t); s != nil {
		if namedType(t) != nil {
			return l.codec(root, t, false, n)
		}
		return l.decodeFields(root, s, n)
	}
	m, v := &ir.Local{Name: "m"}, &ir.Local{Name: "v"}
	return &ir.Func{Params: []*ir.Local{m, v}, OneLine: true, Body: []ir.Stmt{&ir.Return{
		X: l.decode(root, &ir.LocalRef{Local: m}, &ir.LocalRef{Local: v}, t, n, true),
	}}}
}

// encoder returns a function that converts a value of any type to one for
// JSON.stringify.
func (l *lower) encoder(t types.Type, v1 bool, n ast.Node) ir.Expr {
	root := &ir.Codec{V1: v1}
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
			report((&ir.JSON{Type: dep, Encode: encode, V1: c.V1}).Codec())
		}
	}
	report(c)
}

// codec returns a reference to the codec of a named struct type, for use by the
// codec user.
func (l *lower) codec(user *ir.Codec, t types.Type, encode bool, n ast.Node) ir.Expr {
	ti := l.typeInfo(t)
	user.Deps = append(user.Deps, ti)
	ref := &ir.JSON{Type: ti, Encode: encode, V1: user.V1}
	c := ref.Codec()
	c.V1 = user.V1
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
	if c.V1 {
		name += "v1"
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
	tagged := false
	names := map[string]bool{}
	for i := range s.NumFields() {
		field := s.Field(i)
		tag, hasTag := reflect.StructTag(s.Tag(i)).Lookup("json")
		tagged = tagged || hasTag
		key, opts, _ := strings.Cut(tag, ",")
		if tag == "-" {
			continue
		}
		if field.Embedded() && key == "" {
			c.Problem("using JSON with a struct that has embedded fields")
			continue
		}
		if !field.Exported() {
			if hasTag && !c.V1 {
				c.Problem("a JSON tag of a field that is not exported")
			}
			continue
		}
		f := jsonField{Var: field, key: key}
		if opts != "" {
			f.opts = strings.Split(opts, ",")
		}
		if key == "" {
			f.key = field.Name()
		}
		if !c.V1 {
			if strings.ContainsAny(key, "\\'\"`") || strings.HasSuffix(tag, ",") {
				c.Problem("the JSON tag " + strconv.Quote(tag))
				continue
			}
			for _, opt := range f.opts {
				if opt != "string" && opt != "omitempty" && opt != "omitzero" && opt != "case:strict" {
					c.Problem("the option " + opt + " in JSON tags")
				}
			}
		}
		if slices.Contains(f.opts, "string") {
			c.Problem("the string option in JSON tags")
			continue
		}
		if names[f.key] {
			c.Problem("two fields with the name " + f.key + " in JSON")
		}
		names[f.key] = true
		out = append(out, f)
	}
	if !c.V1 && len(out) == 0 && s.NumFields() > 0 && !tagged && len(c.Problems) == 0 {
		c.Problem("using JSON with a struct that has no exported fields")
	}
	return out
}

// recursive reports whether t is a type such as []t, which would need a function of its own.
// If not, the caller must call the result when it is done with t.
func recursive(c *ir.Codec, t types.Type) (done func(), ok bool) {
	named := namedType(t)
	if named == nil {
		return func() {}, false
	}
	for _, other := range c.Open {
		if types.Identical(other, named) {
			return nil, true
		}
	}
	c.Open = append(c.Open, named)
	return func() { c.Open = c.Open[:len(c.Open)-1] }, false
}

// decodeFields returns a function that sets the fields of a struct to those of an object. For
// null it does nothing, as in Go.
func (l *lower) decodeFields(c *ir.Codec, s *types.Struct, n ast.Node) *ir.Func {
	m, v := &ir.Local{Name: "m"}, &ir.Local{Name: "v"}
	f := &ir.Func{Params: []*ir.Local{m, v}}
	fields := jsonFields(c, s)
	if len(fields) > 0 {
		f.Body = append(f.Body, &ir.Assign{Op: "??=", Target: &ir.LocalRef{Local: v}, X: &ir.Object{}})
	}
	for _, field := range fields {
		t := field.Type()
		in := &ir.Member{X: &ir.LocalRef{Local: v}, Name: field.key}
		target := &ir.Member{X: &ir.LocalRef{Local: m}, Name: field.Name()}
		x := l.decode(c, target, in, t, n, false)
		if l.structType(t) != nil && !l.typeInfo(t).Ref {
			f.Body = append(f.Body, &ir.ExprStmt{X: x}) // it changes the struct
			continue
		}
		set := ir.Stmt(&ir.Assign{Op: "=", Target: target, X: x})
		switch t.Underlying().(type) {
		case *types.Pointer, *types.Slice, *types.Map: // null sets them to nil
			set = &ir.If{Cond: &ir.Binary{Op: "!==", X: in, Y: &ir.Undefined{}}, Then: []ir.Stmt{set}}
		}
		f.Body = append(f.Body, set)
	}
	f.Body = append(f.Body, &ir.Return{X: &ir.LocalRef{Local: m}})
	return f
}

// decode converts a parsed JSON value to type t, for the codec c. x can be null, and can be
// used more than once. old is the value before, or nil if it is zero. If generic is set, t can
// contain type parameters of the function that is being lowered.
func (l *lower) decode(c *ir.Codec, old, x ir.Expr, t types.Type, n ast.Node, generic bool) ir.Expr {
	orOld := func() ir.Expr {
		if old != nil {
			return old
		}
		return l.zero(t, n)
	}
	if tp := typeParam(t); tp != nil {
		if !generic {
			return c.Problem("decoding JSON into a generic struct")
		}
		return &ir.Call{Fun: l.hiddenLocal(tp, hiddenJSON("json", c), ""), Args: []ir.Expr{orOld(), x}}
	}
	isNull := &ir.Binary{Op: "==", X: x, Y: &ir.Null{}}
	if isTime(t) {
		return &ir.Cond{Test: isNull, A: orOld(), B: &ir.Call{Fun: dateParse(), Args: []ir.Expr{x}}}
	}
	if m := jsonMethod(t, "Unmarshal"); m != "" {
		return c.Problem("decoding JSON with " + m)
	}
	if isDuration(c, t) {
		return c.Problem(durationProblem)
	}
	// each returns a function that converts an item. It is nil if items stay as they are.
	each := func(elem types.Type) ir.Expr {
		if b, ok := elem.Underlying().(*types.Basic); ok && typeParam(elem) == nil && jsonBasic(b) && jsonMethod(elem, "Unmarshal") == "" && !isDuration(c, elem) {
			return nil
		}
		if isTime(elem) {
			return dateParse()
		}
		item := &ir.Local{Name: "x"}
		return &ir.Func{Params: []*ir.Local{item}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: l.decode(c, nil, &ir.LocalRef{Local: item}, elem, n, generic)}}}
	}
	if s := l.structType(t); s != nil {
		if l.typeInfo(t).Ref {
			old = nil // other structs can have the same one
		}
		var f ir.Expr
		if namedType(t) != nil {
			f = l.codec(c, t, false, n)
		} else {
			f = l.decodeFields(c, s, n)
		}
		return &ir.Call{Fun: f, Args: []ir.Expr{orOld(), x}}
	}
	done, again := recursive(c, t)
	if again {
		return c.Problem("using JSON with the recursive type " + l.typeName(t))
	}
	defer done()
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if jsonBasic(u) {
			return &ir.Binary{Op: "??", X: x, Y: orOld()}
		}
	case *types.Pointer:
		elem := u.Elem()
		var to ir.Expr
		if l.structType(elem) != nil && old != nil {
			to = &ir.Binary{Op: "??", X: old, Y: l.zero(elem, n)}
		}
		return &ir.Cond{Test: isNull, A: &ir.Null{}, B: l.toPtr(ifNotNull(l.decode(c, to, x, elem, n, generic), x), elem)}
	case *types.Slice:
		if isByte(u.Elem()) {
			break
		}
		if f := each(u.Elem()); f != nil {
			x = &ir.Call{Fun: &ir.Member{X: x, Name: "map", Optional: true}, Args: []ir.Expr{f}}
		}
		return &ir.Binary{Op: "??", X: x, Y: &ir.Array{}}
	case *types.Array:
		if !c.V1 { // it must have the right length
			if isByte(u.Elem()) {
				break
			}
			if f := each(u.Elem()); f != nil {
				return &ir.Binary{Op: "??", X: &ir.Call{Fun: &ir.Member{X: x, Name: "map", Optional: true}, Args: []ir.Expr{f}}, Y: orOld()}
			}
			return &ir.Binary{Op: "??", X: x, Y: orOld()}
		}
		i := &ir.Local{Name: "i"}
		at := &ir.Index{X: x, I: &ir.LocalRef{Local: i}}
		out := ir.Expr(&ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Array"}, Name: "from"}, Args: []ir.Expr{
			&ir.Object{Props: []ir.Prop{{Name: "length", Value: &ir.Lit{Text: strconv.FormatInt(u.Len(), 10)}}}},
			&ir.Func{Params: []*ir.Local{{Name: "_"}, i}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: l.decode(c, nil, at, u.Elem(), n, generic)}}},
		}})
		return &ir.Cond{Test: isNull, A: orOld(), B: out}
	case *types.Map:
		if !jsonKey(u) {
			break
		}
		if m := jsonMethod(u.Key(), "Unmarshal"); m != "" {
			return c.Problem("decoding JSON with " + m)
		}
		args := []ir.Expr{orOld(), x}
		if isDuration(c, u.Key()) {
			return c.Problem(durationProblem)
		}
		f := each(u.Elem())
		if !isString(u.Key()) {
			if f == nil {
				f = &ir.Null{}
			}
			args = append(args, f, &ir.Global{Name: "Number"})
		} else if f != nil {
			args = append(args, f)
		}
		return &ir.Call{Fun: &ir.Polyfill{Name: "mapFromJSON"}, Args: args}
	}
	return c.Problem("decoding JSON into " + l.typeName(t))
}

// ifNotNull simplifies a result of decode, for when x is known not to be null.
func ifNotNull(decoded, x ir.Expr) ir.Expr {
	switch d := decoded.(type) {
	case *ir.Binary:
		if d.Op == "??" && d.X == x {
			return x
		}
	case *ir.Cond:
		if test, ok := d.Test.(*ir.Binary); ok && test.Op == "==" && test.X == x {
			return d.B
		}
	}
	return decoded
}

// dateParse returns the function that converts the text of a time.Time, which is a number of
// milliseconds.
func dateParse() ir.Expr { return &ir.Member{X: &ir.Global{Name: "Date"}, Name: "parse"} }

func hiddenJSON(kind string, c *ir.Codec) string {
	if c.V1 {
		return kind + "v1"
	}
	return kind
}

// isDuration reports whether t is time.Duration, which has no format in v2.
func isDuration(c *ir.Codec, t types.Type) bool {
	n := namedType(t)
	return !c.V1 && n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "time" && n.Obj().Name() == "Duration"
}

const durationProblem = "using JSON with time.Duration, which has no format in encoding/json/v2 (use a number or a string)"

// jsonBasic reports whether JSON has values of a basic type.
func jsonBasic(b *types.Basic) bool {
	return b.Info()&(types.IsInteger|types.IsFloat|types.IsString|types.IsBoolean) != 0
}

// jsonKey reports whether the keys of a map can be those of an object.
func jsonKey(m *types.Map) bool {
	k, ok := m.Key().Underlying().(*types.Basic)
	return ok && typeParam(m.Key()) == nil && k.Info()&(types.IsInteger|types.IsString) != 0
}

// jsonMethod returns the name of the method with which t changes its JSON, or "". prefix is
// Marshal or Unmarshal. For pointers, it is always "".
func jsonMethod(t types.Type, prefix string) string {
	if _, ok := types.Unalias(t).(*types.Pointer); ok {
		return "" // the type that it points to is checked too
	}
	for _, m := range []string{prefix + "JSON", prefix + "JSONTo", prefix + "JSONFrom", prefix + "Text"} {
		if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
			return m
		}
	}
	return ""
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
		if isTime(t) {
			if zero {
				v = &ir.Cond{Test: &ir.Binary{Op: "===", X: in, Y: l.zero(t, n)}, A: &ir.Undefined{}, B: v}
			}
		} else if empty && !c.V1 {
			v = omitEmpty(c, v, in, t)
			switch t.Underlying().(type) {
			case *types.Basic:
				if zero {
					v = &ir.Binary{Op: "||", X: v, Y: &ir.Undefined{}}
				}
			case *types.Struct, *types.Array:
				if zero {
					v = c.Problem("the omitzero option for a struct or an array in JSON tags")
				}
			}
		} else if empty || zero {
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
					v = &ir.Cond{Test: &ir.Binary{Op: "==", X: in, Y: &ir.Null{}}, A: &ir.Undefined{}, B: v}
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

// omitEmpty makes v, which encodes the field in, undefined if it is null or an empty string,
// array, or object, as the omitempty option does in v2.
func omitEmpty(c *ir.Codec, v, in ir.Expr, t types.Type) ir.Expr {
	hasSize := func(name string) ir.Expr {
		// It is false for undefined, the size of a nil map.
		return &ir.Cond{Test: &ir.Binary{Op: ">", X: &ir.Member{X: in, Name: name, Optional: name == "size"}, Y: &ir.Lit{Text: "0"}}, A: v, B: &ir.Undefined{}}
	}
	p, isPtr := t.Underlying().(*types.Pointer)
	if isPtr {
		t = p.Elem()
	}
	if isTime(t) {
		if isPtr {
			return &ir.Binary{Op: "??", X: v, Y: &ir.Undefined{}}
		}
		return v
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			return &ir.Binary{Op: "||", X: v, Y: &ir.Undefined{}}
		}
	case *types.Slice:
		if !isPtr {
			return hasSize("length")
		}
		return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
	case *types.Map:
		if !isPtr {
			return hasSize("size")
		}
		return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
	case *types.Array:
		if u.Len() == 0 {
			return &ir.Undefined{}
		}
	case *types.Struct:
		always := slices.ContainsFunc(jsonFields(&ir.Codec{V1: c.V1}, u), func(f jsonField) bool {
			return !slices.Contains(f.opts, "omitempty") && !slices.Contains(f.opts, "omitzero")
		})
		if !always {
			return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
		}
	case *types.Pointer:
		return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
	}
	if isPtr {
		return &ir.Binary{Op: "??", X: v, Y: &ir.Undefined{}}
	}
	return v
}

// encode converts x, of type t, to a value for JSON.stringify. x can be used more
// than once. If generic is set, t can contain type parameters of the function that
// is being lowered.
func (l *lower) encode(c *ir.Codec, x ir.Expr, t types.Type, n ast.Node, generic bool) ir.Expr {
	if tp := typeParam(t); tp != nil {
		if !generic {
			return c.Problem("encoding a generic struct as JSON")
		}
		return &ir.Call{Fun: l.hiddenLocal(tp, hiddenJSON("encode", c), ""), Args: []ir.Expr{x}}
	}
	if isTime(t) {
		date := &ir.NewExpr{Fun: &ir.Global{Name: "Date"}, Args: []ir.Expr{x}}
		return &ir.Call{Fun: &ir.Member{X: date, Name: "toISOString"}}
	}
	if m := jsonMethod(t, "Marshal"); m != "" {
		return c.Problem("encoding JSON with " + m)
	}
	if isDuration(c, t) {
		return c.Problem(durationProblem)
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
	if l.structType(t) == nil {
		done, again := recursive(c, t)
		if again {
			return c.Problem("using JSON with the recursive type " + l.typeName(t))
		}
		defer done()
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
		if c.V1 || !isByte(u.Elem()) {
			return each(x, u.Elem())
		}
	case *types.Map:
		if !jsonKey(u) {
			break
		}
		if isDuration(c, u.Key()) {
			return c.Problem(durationProblem)
		}
		if m := jsonMethod(u.Key(), "Marshal"); m != "" {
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
		object := func(entries ir.Expr) ir.Expr {
			return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Object"}, Name: "fromEntries"}, Args: []ir.Expr{entries}}
		}
		if c.V1 {
			return orNull(object(entries))
		}
		if call, ok := entries.(*ir.Call); ok {
			call.Args[0] = &ir.Binary{Op: "??", X: x, Y: &ir.Array{}}
			return object(call)
		}
		return object(&ir.Binary{Op: "??", X: x, Y: &ir.Array{}})
	case *types.Interface:
		return c.Problem("encoding an interface as JSON (use a struct instead)")
	}
	return c.Problem("encoding " + l.typeName(t) + " as JSON")
}
