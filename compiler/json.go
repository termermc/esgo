package compiler

import (
	"go/ast"
	"go/token"
	"go/types"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

const jsonPath = "encoding/json"

// decoder returns a function that converts parsed JSON to a value of any type. Its second
// parameter is the old value, which the result can contain, as in Go. If fresh is set, that
// can be missing, and it returns the zero value if it gets nothing.
func (l *lower) decoder(t types.Type, v1, fresh bool, n ast.Node) ir.Expr {
	root := &ir.Codec{V1: v1}
	defer l.reportCodec(root, false, n)
	return l.decodeFunc(root, t, fresh, n)
}

// encoder returns a function that converts a value of any type to one for
// JSON.stringify.
func (l *lower) encoder(t types.Type, v1 bool, n ast.Node) ir.Expr {
	root := &ir.Codec{V1: v1}
	defer l.reportCodec(root, true, n)
	return l.encodeFunc(root, t, n)
}

func (l *lower) decodeFunc(c *ir.Codec, t types.Type, fresh bool, n ast.Node) ir.Expr {
	v, m := &ir.Local{Name: "v"}, &ir.Local{Name: "m"}
	in, old := &ir.LocalRef{Local: v}, &oldValue{&ir.LocalRef{Local: m}, fresh}
	if s := l.structType(t); s == nil || jsonMethod(t, "Unmarshal") != "" {
		return arrow(l.decode(c, old, in, t, n), v, m)
	} else if namedType(t) == nil {
		return l.decodeFields(c, t, s, fresh, n)
	}
	return arrow(l.callDecoder(c, t, old, in, n), v, m)
}

// decodeEach returns a function that converts an item of a list or map. If onlyItem is not
// set, callers can also pass an old value, which it ignores.
func (l *lower) decodeEach(c *ir.Codec, t types.Type, onlyItem bool, n ast.Node) ir.Expr {
	x := &ir.Local{Name: "x"}
	result := l.decode(c, nil, &ir.LocalRef{Local: x}, t, n)
	if onlyItem {
		return arrow(result, x)
	}
	return &ir.Func{Params: []*ir.Local{x}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: result}}}
}

func (l *lower) encodeFunc(c *ir.Codec, t types.Type, n ast.Node) ir.Expr {
	x := &ir.Local{Name: "x"}
	return arrow(l.encode(c, &ir.LocalRef{Local: x}, t, n), x)
}

// arrow returns a function with a result, or only f if the result is f(params).
func arrow(result ir.Expr, params ...*ir.Local) ir.Expr {
	if call, ok := result.(*ir.Call); ok && slices.EqualFunc(call.Args, params, func(arg ir.Expr, p *ir.Local) bool {
		ref, ok := arg.(*ir.LocalRef)
		return ok && ref.Local == p
	}) {
		switch call.Fun.(type) {
		case *ir.JSON, *ir.Polyfill, *ir.LocalRef, *ir.SymRef:
			return call.Fun
		}
	}
	// The caller can pass more than the function uses.
	for len(params) > 1 && !refers(result, params[len(params)-1]) {
		params = params[:len(params)-1]
	}
	return &ir.Func{Params: params, OneLine: true, Body: []ir.Stmt{&ir.Return{X: result}}}
}

func refers(x ir.Expr, l *ir.Local) bool {
	found := false
	ir.Walk(x, func(n any) bool {
		if ref, ok := n.(*ir.LocalRef); ok && ref.Local == l {
			found = true
		}
		return !found
	})
	return found
}

// reportCodec reports why a codec cannot work. The codecs it uses could have been
// created for another package, so every use must report their problems.
func (l *lower) reportCodec(c *ir.Codec, encode bool, n ast.Node) {
	seen := map[*ir.Codec]bool{}
	reported := map[string]bool{}
	var report func(c *ir.Codec)
	report = func(c *ir.Codec) {
		if seen[c] {
			return
		}
		seen[c] = true
		for _, what := range c.Problems {
			if !reported[what] { // also a problem of a struct that embeds it
				reported[what] = true
				l.unsupported(n, what)
			}
		}
		for _, dep := range c.Deps {
			report((&ir.JSON{Type: dep, Encode: encode, V1: c.V1}).Codec())
		}
	}
	report(c)
}

// oldValue is what a value was before decoding. If maybe is set, it can be undefined or null.
type oldValue struct {
	ir.Expr
	maybe bool
}

// callDecoder calls the decoder of a named struct type, for the codec user. The decoder
// changes the old struct, or creates one if there is none.
func (l *lower) callDecoder(user *ir.Codec, t types.Type, old *oldValue, x ir.Expr, n ast.Node) ir.Expr {
	ref := l.codec(user, t, false, n)
	ref.Fresh = old == nil || old.maybe
	args := append([]ir.Expr{x}, l.codecArgs(user, ref, t, n)...)
	if old != nil {
		args = append(args, old.Expr)
	}
	return &ir.Call{Fun: ref, Args: args}
}

// codecArgs returns what the codec of a generic struct needs to know about its type
// arguments.
func (l *lower) codecArgs(user *ir.Codec, ref *ir.JSON, t types.Type, n ast.Node) []ir.Expr {
	var out []ir.Expr
	needs, _ := ref.Codec().Needs.(map[hiddenArg]bool)
	for _, h := range sortedHidden(needs) {
		t := namedType(t).TypeArgs().At(h.param)
		var arg ir.Expr
		switch h.kind {
		case "zero":
			arg = l.zeroFunc(t, n)
		case "boxed":
			arg = l.boxFlag(t)
		case "json", "jsonv1":
			if l.structType(t) != nil && l.typeInfo(t).Ref {
				// Other structs can have the old value too, so this does not use it.
				arg = l.decodeEach(user, t, false, n)
			} else {
				arg = l.decodeFunc(user, t, true, n)
			}
		default:
			arg = l.encodeFunc(user, t, n)
		}
		out = append(out, arg)
	}
	return out
}

// codec returns a reference to the codec of a named struct type, for use by the
// codec user.
func (l *lower) codec(user *ir.Codec, t types.Type, encode bool, n ast.Node) *ir.JSON {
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
	if l.codecs != nil {
		l.createCodec(ref, n)
		return ref
	}
	// Codecs of generic structs can use each other. What they need of their type
	// arguments is only known when all of them exist, so this repeats until nothing is new.
	l.codecs = map[*ir.Codec]bool{}
	for again := true; again; {
		l.needsMore = false
		l.createCodec(ref, n)
		if again = l.needsMore; again {
			for c := range l.codecs {
				c.Decl = nil
			}
		}
	}
	l.codecs = nil
	return ref
}

func (l *lower) createCodec(ref *ir.JSON, n ast.Node) {
	c, ti := ref.Codec(), ref.Type
	c.Problems, c.Deps = nil, nil
	if ti.External {
		c.Problem("using JSON with a type from an external package")
		return
	}
	needs, _ := c.Needs.(map[hiddenArg]bool)
	if !l.codecs[c] {
		l.codecs[c] = true
		needs = map[hiddenArg]bool{}
		c.Needs = needs
	}
	c.CreatedIn = l.pkg
	name := ti.Sym.Name + "_fromJSON"
	if ref.Encode {
		name = ti.Sym.Name + "_toJSON"
	}
	if c.V1 {
		name += "v1"
	}
	// It is set before the body exists, because the type can contain itself.
	c.Decl = &ir.Decl{Sym: l.sym(ti.Sym.Pkg, name, ir.SymFunc, false), Pos: ti.Pos}

	ctx := &funcCtx{name: "codec", facts: &funcFacts{Hidden: needs}, hidden: map[hiddenArg]*ir.Local{}, codec: true}
	if l.fn != nil {
		ctx.node = l.fn.node
	}
	for tp := range ti.Named.TypeParams().TypeParams() {
		ctx.tparams = append(ctx.tparams, tp)
	}
	hidden := ctx.addHidden()
	outer := l.fn
	l.fn = ctx
	if ref.Encode {
		x := &ir.Local{Name: "x"}
		c.Decl.Func = &ir.Func{Params: []*ir.Local{x}}
		c.Decl.Func.Body = []ir.Stmt{&ir.Return{X: l.encodeFields(c, &ir.LocalRef{Local: x}, ti.Struct, n)}}
		c.Fresh = nil
	} else {
		c.Fresh = l.decodeFields(c, ti.Named, ti.Struct, true, n)
		// The first statement creates the struct.
		c.Decl.Func = &ir.Func{Params: c.Fresh.Params, Body: c.Fresh.Body[1:]}
	}
	if len(hidden) > 0 {
		f := c.Decl.Func
		f.Params = slices.Insert(f.Params, 1, hidden...)
		if c.Fresh != nil {
			c.Fresh.Params = f.Params
		}
	}
	l.fn = outer
}

// jsonField is a struct field that JSON has too, or an embedded struct whose fields are in
// the same JSON object as those of the struct around it.
type jsonField struct {
	*types.Var
	key  string // "" for embedded structs
	opts []string
	// fields holds the fields of an embedded struct that JSON has. If whole is set, they are
	// the same ones as for that struct alone, so that its codec can be used.
	fields []*jsonField
	whole  bool
	tagged bool
}

// allFields returns the fields of list, and of embedded structs in it.
func allFields(list []*jsonField) []*jsonField {
	var out []*jsonField
	for _, f := range list {
		if f.key == "" {
			out = append(out, allFields(f.fields)...)
		} else {
			out = append(out, f)
		}
	}
	return out
}

// jsonFields returns the fields of a struct that JSON has too.
func jsonFields(c *ir.Codec, s *types.Struct) []*jsonField {
	out := visibleFields(fieldTree(c, s, nil))
	var compare func(list []*jsonField)
	compare = func(list []*jsonField) {
		for _, f := range list {
			if f.key == "" {
				elem, _ := deref(f.Type())
				own := visibleFields(fieldTree(&ir.Codec{V1: c.V1}, elem.Underlying().(*types.Struct), nil))
				f.whole = namedType(elem) != nil && len(allFields(own)) == len(allFields(f.fields))
				compare(f.fields)
			}
		}
	}
	compare(out)
	return out
}

// visibleFields removes fields that others with the same name hide. As in Go, those in fewer
// embedded structs win, then those with a tag. If several are left, JSON has none of them.
func visibleFields(tree []*jsonField) []*jsonField {
	type found struct {
		depth  int
		tagged bool
		field  *jsonField // nil if there are several
	}
	best := map[string]found{}
	var find func(list []*jsonField, depth int)
	find = func(list []*jsonField, depth int) {
		for _, f := range list {
			if f.key == "" {
				find(f.fields, depth+1)
				continue
			}
			old, ok := best[f.key]
			switch {
			case !ok || depth < old.depth || depth == old.depth && f.tagged && !old.tagged:
				best[f.key] = found{depth, f.tagged, f}
			case depth == old.depth && f.tagged == old.tagged:
				old.field = nil
				best[f.key] = old
			}
		}
	}
	find(tree, 0)
	var keep func(list []*jsonField) []*jsonField
	keep = func(list []*jsonField) []*jsonField {
		var out []*jsonField
		for _, f := range list {
			if f.key == "" {
				f.fields = keep(f.fields)
				if len(f.fields) == 0 {
					continue
				}
			} else if best[f.key].field != f {
				continue
			}
			out = append(out, f)
		}
		return out
	}
	return keep(tree)
}

// fieldTree returns the fields of a struct, including those that others hide. around holds
// the structs that s is embedded in.
func fieldTree(c *ir.Codec, s *types.Struct, around []types.Type) []*jsonField {
	var out []*jsonField
	any := false // whether there could be a reason to have no fields
	names := map[string]bool{}
	for i := range s.NumFields() {
		field := s.Field(i)
		tag, hasTag := reflect.StructTag(s.Tag(i)).Lookup("json")
		any = any || hasTag || field.Embedded()
		key, opts, _ := strings.Cut(tag, ",")
		if tag == "-" {
			continue
		}
		f := &jsonField{Var: field, key: key, tagged: key != ""}
		if opts != "" {
			f.opts = strings.Split(opts, ",")
		}
		elem, _ := deref(field.Type())
		inner, isStruct := elem.Underlying().(*types.Struct)
		if key == "" && (field.Embedded() && (isStruct || !c.V1) || slices.Contains(f.opts, "embed")) {
			other := slices.ContainsFunc(f.opts, func(opt string) bool { return opt != "embed" && opt != "inline" })
			switch {
			case !isStruct:
				c.Problem("using JSON with the embedded field " + field.Name() + ", which is not a struct and has no JSON name,")
			case other && !c.V1:
				c.Problem("an option in the JSON tag of an embedded struct")
			case isTime(elem), !c.V1 && (jsonMethod(elem, "Marshal") != "" || jsonMethod(elem, "Unmarshal") != ""):
				c.Problem("using JSON with the embedded field " + field.Name() + ", whose type has its own JSON methods,")
			case !slices.ContainsFunc(around, func(t types.Type) bool { return types.Identical(t, elem) }):
				f.fields = fieldTree(c, inner, append(slices.Clone(around), elem))
				out = append(out, f)
			}
			continue
		}
		if !field.Exported() && !(field.Embedded() && isStruct) {
			if hasTag && !c.V1 {
				c.Problem("a JSON tag of a field that is not exported")
			}
			continue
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
	if !c.V1 && len(out) == 0 && s.NumFields() > 0 && !any && len(c.Problems) == 0 {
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
// null it does nothing, as in Go. If fresh is set, its first statement creates the struct if
// there is none.
func (l *lower) decodeFields(c *ir.Codec, t types.Type, s *types.Struct, fresh bool, n ast.Node) *ir.Func {
	v, m := &ir.Local{Name: "v"}, &ir.Local{Name: "m"}
	f := &ir.Func{Params: []*ir.Local{v, m}}
	fields := jsonFields(c, s)
	if len(fields) > 0 {
		f.Body = append(f.Body, &ir.Assign{Op: "=", Target: &ir.LocalRef{Local: v}, X: read("readObject", &ir.LocalRef{Local: v})})
	}
	f.Body = append(f.Body, l.decodeInto(c, &ir.LocalRef{Local: m}, v, fields, n)...)
	f.Body = append(f.Body, &ir.Return{X: &ir.LocalRef{Local: m}})
	if fresh {
		// Only now is it known whether there are decoders for type parameters.
		f.Body = slices.Insert(f.Body, 0, ir.Stmt(&ir.Assign{Op: "??=", Target: &ir.LocalRef{Local: m}, X: l.zero(t, n)}))
	}
	return f
}

// decode converts a parsed JSON value to type t, for the codec c. x can be null, and can be
// used more than once. old is nil if there is no old value, or it does not matter.
func (l *lower) decode(c *ir.Codec, old *oldValue, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	orOld := func() ir.Expr {
		switch {
		case old == nil:
			return l.zero(t, n)
		case old.maybe:
			return &ir.Binary{Op: "??", X: old.Expr, Y: l.zero(t, n)}
		}
		return old.Expr
	}
	if tp := typeParam(t); tp != nil {
		if f, _ := l.tparamIndex(tp); f == nil {
			return c.Problem(localProblem)
		}
		args := []ir.Expr{x}
		if old != nil {
			args = append(args, old.Expr)
		}
		return &ir.Call{Fun: l.hiddenLocal(tp, hiddenJSON("json", c), ""), Args: args}
	}
	isNull := &ir.Binary{Op: "==", X: x, Y: &ir.Null{}}
	if isTime(t) {
		return read("readTime", x, orOld())
	}
	if m := jsonMethod(t, "Unmarshal"); jsonSignatures[m] != "" && !isInterface(t) {
		if l.structType(t) != nil && l.typeInfo(t).Ref {
			old = nil
		}
		return l.deref(l.decodeWith(c, m, orOld(), x, t, n), t)
	} else if m != "" {
		return c.Problem("decoding JSON with " + m)
	}
	if isDuration(c, t) {
		return c.Problem(durationProblem)
	}
	if s := l.structType(t); s != nil {
		if l.typeInfo(t).Ref {
			old = nil // other structs can have the same one
		}
		if namedType(t) != nil {
			return l.callDecoder(c, t, old, x, n)
		}
		args := []ir.Expr{x}
		if old != nil {
			args = append(args, old.Expr)
		}
		return &ir.Call{Fun: l.decodeFields(c, t, s, old == nil || old.maybe, n), Args: args}
	}
	done, again := recursive(c, t)
	if again {
		return c.Problem("using JSON with the recursive type " + l.typeName(t))
	}
	defer done()
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if jsonBasic(u) {
			return readBasic(u, x, orOld())
		}
	case *types.Pointer:
		elem := u.Elem()
		if m := jsonMethod(elem, "Unmarshal"); jsonSignatures[m] != "" && typeParam(elem) == nil && !isTime(elem) && !isInterface(elem) {
			start := l.zero(elem, n)
			if old != nil && !l.needsBox(elem) {
				start = &ir.Binary{Op: "??", X: old.Expr, Y: start}
			}
			return &ir.Cond{Test: isNull, A: &ir.Null{}, B: l.decodeWith(c, m, start, x, elem, n)}
		}
		var to *oldValue
		if l.structType(elem) != nil && old != nil {
			to = &oldValue{old.Expr, true}
		}
		return &ir.Cond{Test: isNull, A: &ir.Null{}, B: l.toPtr(ifNotNull(l.decode(c, to, x, elem, n), x), elem)}
	case *types.Slice:
		if isBase64(c, t) {
			return &ir.Call{Fun: &ir.Polyfill{Name: "fromBase64"}, Args: []ir.Expr{&ir.Binary{Op: "??", X: x, Y: &ir.StrLit{}}}}
		}
		return read("readList", x, l.decodeEach(c, u.Elem(), true, n))
	case *types.Array:
		if !c.V1 { // it must have the right length
			if isBase64(c, t) {
				return &ir.Cond{Test: isNull, A: orOld(), B: &ir.Call{Fun: &ir.Polyfill{Name: "fromBase64"}, Args: []ir.Expr{x}}}
			}
			return &ir.Cond{Test: isNull, A: orOld(), B: read("readList", x, l.decodeEach(c, u.Elem(), true, n))}
		}
		size := &ir.Lit{Text: strconv.FormatInt(u.Len(), 10)}
		return &ir.Cond{Test: isNull, A: orOld(), B: read("readArray", x, size, l.decodeEach(c, u.Elem(), true, n))}
	case *types.Map:
		if !jsonKey(u) {
			break
		}
		if isDuration(c, u.Key()) {
			return c.Problem(durationProblem)
		}
		var key ir.Expr
		if m := keyMethod(c, u.Key(), "Unmarshal"); jsonSignatures[m] != "" {
			k := &ir.Local{Name: "k"}
			key = arrow(l.deref(l.decodeWith(c, m, l.zero(u.Key(), n), &ir.LocalRef{Local: k}, u.Key(), n), u.Key()), k)
		} else if m != "" {
			return c.Problem("decoding JSON with " + m)
		} else if !isString(u.Key()) {
			k := &ir.Local{Name: "k"}
			key = arrow(readBasic(u.Key().Underlying().(*types.Basic), read("readKey", &ir.LocalRef{Local: k}), nil), k)
		}
		m := ir.Expr(&ir.Null{})
		if old != nil {
			m = old.Expr
		}
		args := []ir.Expr{x, m, l.decodeEach(c, u.Elem(), true, n)}
		if key != nil {
			args = append(args, key)
		}
		return &ir.Call{Fun: &ir.Polyfill{Name: "mapFromJSON"}, Args: args}
	}
	return c.Problem("decoding JSON into " + l.typeName(t))
}

// ifNotNull simplifies a result of decode, for when x is known not to be null.
func ifNotNull(decoded, x ir.Expr) ir.Expr {
	switch d := decoded.(type) {
	case *ir.Call:
		if p, ok := d.Fun.(*ir.Polyfill); ok && readsValue[p.Name] && d.Args[0] == x {
			return &ir.Call{Fun: p, Args: d.Args[:len(d.Args)-1]} // without the old value
		}
	case *ir.Cond:
		if test, ok := d.Test.(*ir.Binary); ok && test.Op == "==" && test.X == x {
			return d.B
		}
	}
	return decoded
}

// read calls a polyfill that checks the type of a parsed JSON value. Without that, a value of
// another type could do harm: a string such as "__proto__" as the index of a slice gives
// access to the prototype of all arrays.
func read(polyfill string, args ...ir.Expr) ir.Expr {
	return &ir.Call{Fun: &ir.Polyfill{Name: polyfill}, Args: args}
}

// readsValue holds the polyfills whose last argument is the result for null.
var readsValue = map[string]bool{
	"readInt": true, "readUint": true, "readRange": true, "readFloat": true, "readString": true, "readBool": true, "readTime": true,
}

// readBasic returns x if it is a value of type b, or old if it is null or undefined. old can
// be nil if x is neither.
func readBasic(b *types.Basic, x, old ir.Expr) ir.Expr {
	name, args := "readInt", []ir.Expr{x}
	switch k, isInt := intKindOf(b); {
	case b.Info()&types.IsString != 0:
		name = "readString"
	case b.Info()&types.IsBoolean != 0:
		name = "readBool"
	case !isInt:
		name = "readFloat"
	case k.bits != 0:
		low, high := int64(0), int64(1)<<k.bits-1
		if k.signed {
			low, high = -1<<(k.bits-1), 1<<(k.bits-1)-1
		}
		name = "readRange"
		args = append(args, &ir.Lit{Text: strconv.FormatInt(low, 10)}, &ir.Lit{Text: strconv.FormatInt(high, 10)})
	case !k.signed:
		name = "readUint"
	}
	if old != nil {
		args = append(args, old)
	}
	return read(name, args...)
}

// inherited holds the names that every JavaScript object has.
var inherited = map[string]bool{
	"constructor": true, "hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toLocaleString": true, "toString": true, "valueOf": true, "__proto__": true, "__defineGetter__": true,
	"__defineSetter__": true, "__lookupGetter__": true, "__lookupSetter__": true,
}

func hasOwn(x, key ir.Expr) ir.Expr {
	return &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Object"}, Name: "hasOwn"}, Args: []ir.Expr{x, key}}
}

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

const localProblem = "using JSON with a type declared in a generic function"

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
	for _, m := range []string{prefix + "JSONTo", prefix + "JSONFrom"} {
		if obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m); obj != nil {
			return m
		}
	}
	if prefix == "Marshal" {
		return methodOf(t, "MarshalJSON", "AppendText", "MarshalText")
	}
	return methodOf(t, "UnmarshalJSON", "UnmarshalText")
}

// isBase64 reports whether JSON has the slice or array type t as a base64 string.
// encoding/json only does that for slices, but also if the type of the bytes has a name.
func isBase64(c *ir.Codec, t types.Type) bool {
	switch u := t.Underlying().(type) {
	case *types.Slice:
		if c.V1 {
			return isByte(u.Elem()) && jsonMethod(u.Elem(), "Marshal") == "" && jsonMethod(u.Elem(), "Unmarshal") == ""
		}
		return types.Identical(u.Elem(), types.Typ[types.Uint8])
	case *types.Array:
		return !c.V1 && types.Identical(u.Elem(), types.Typ[types.Uint8])
	}
	return false
}

// keyMethod is like jsonMethod, for the type of the keys of a map. encoding/json only uses
// methods for text there, and not to encode strings.
func keyMethod(c *ir.Codec, t types.Type, prefix string) string {
	switch {
	case !c.V1:
		return jsonMethod(t, prefix)
	case prefix == "Unmarshal":
		return methodOf(t, "UnmarshalText")
	case isString(t):
		return ""
	}
	return methodOf(t, "AppendText", "MarshalText")
}

var jsonSignatures = map[string]string{
	"MarshalJSON":   "func() ([]byte, error)",
	"MarshalText":   "func() ([]byte, error)",
	"AppendText":    "func([]byte) ([]byte, error)",
	"UnmarshalJSON": "func([]byte) error",
	"UnmarshalText": "func([]byte) error",
	"IsZero":        "func() bool",
}

// methodOf returns the first of the names that is a method of t, or "". As in Go, methods
// with another signature do not count.
func methodOf(t types.Type, names ...string) string {
	for _, m := range names {
		obj, _, _ := types.LookupFieldOrMethod(t, true, nil, m)
		if fn, ok := obj.(*types.Func); ok && hasJSONSignature(fn) {
			return m
		}
	}
	return ""
}

func hasJSONSignature(fn *types.Func) bool {
	sig := fn.Signature()
	plain := types.NewSignatureType(nil, nil, nil, unnamed(sig.Params()), unnamed(sig.Results()), sig.Variadic())
	return types.TypeString(plain, nil) == jsonSignatures[fn.Name()]
}

func unnamed(t *types.Tuple) *types.Tuple {
	var out []*types.Var
	for v := range t.Variables() {
		out = append(out, types.NewVar(token.NoPos, nil, "", types.Unalias(v.Type())))
	}
	return types.NewTuple(out...)
}

// callMethod calls a method of t with the given name. ptr returns a pointer to the value x.
func (l *lower) callMethod(c *ir.Codec, name string, t types.Type, x ir.Expr, ptr func() ir.Expr, args []ir.Expr, n ast.Node) ir.Expr {
	sel := types.NewMethodSet(t).Lookup(nil, name)
	if sel == nil || x == nil {
		sel = types.NewMethodSet(types.NewPointer(t)).Lookup(nil, name)
		x = ptr()
		if c.V1 && (name == "MarshalJSON" || name == "MarshalText" || name == "AppendText") {
			// Whether Go calls it depends on where the value is.
			return c.Problem("using encoding/json with " + name + " of a pointer")
		}
	}
	fn := sel.Obj().(*types.Func)
	if src := l.sources[fn.Pkg().Path()]; src != nil && src.std {
		// The struct embeds it, and esgo's version of the type does not have to have the method.
		return c.Problem("using JSON with a struct that embeds a type of package " + fn.Pkg().Name() + ", such as " + l.typeName(fn.Signature().Recv().Type()) + ",")
	}
	if l.factsFor(funcKey(fn)).Async {
		return c.Problem("using JSON with " + name + " of " + l.typeName(t) + ", which is async,")
	}
	return l.methodCall(n, x, sel, fn, nil, args, ir.Layout{})
}

// encodeWith converts x, whose type has the named method for that.
func (l *lower) encodeWith(c *ir.Codec, name string, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	var args []ir.Expr
	if name == "AppendText" {
		args = []ir.Expr{&ir.Array{}}
	}
	result := l.callMethod(c, name, t, x, func() ir.Expr { return l.toPtr(x, t) }, args, n)
	polyfill := "marshalText"
	if name == "MarshalJSON" {
		fn, _, _ := types.LookupFieldOrMethod(t, true, nil, name)
		if call, ok := result.(*ir.Call); ok {
			if sym := l.factsFor(funcKey(fn.(*types.Func))).ToJSON; sym != nil {
				call.Fun = &ir.SymRef{Sym: sym}
				return call
			}
		}
		polyfill = "marshalJSON"
	}
	return &ir.Call{Fun: &ir.Polyfill{Name: polyfill}, Args: []ir.Expr{result}}
}

// decodeWith returns a pointer to a value of type t that the named method sets.
func (l *lower) decodeWith(c *ir.Codec, name string, old, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	p, b := &ir.Local{Name: "p"}, &ir.Local{Name: "b"}
	set := l.callMethod(c, name, t, nil, func() ir.Expr { return &ir.LocalRef{Local: p} }, []ir.Expr{&ir.LocalRef{Local: b}}, n)
	polyfill := "unmarshalText"
	if name == "UnmarshalJSON" {
		polyfill = "unmarshalJSON"
	}
	return &ir.Call{Fun: &ir.Polyfill{Name: polyfill}, Args: []ir.Expr{l.toPtr(old, t), x, arrow(set, p, b)}}
}

// A MarshalJSON method that returns json.Marshal(y) would create text that the encoder of
// another type has to parse again. So the code of such a method becomes a function T_toJSON,
// which returns the value that y has in JSON, and the method passes that to json.Marshal.

// marshalVersion returns the polyfill that such a method uses, or "" for other functions.
func (l *lower) marshalVersion(d *ast.FuncDecl, fn *types.Func) string {
	if fn.Name() != "MarshalJSON" || recvNamed(fn) == nil || !hasJSONSignature(fn) || fn.Signature().RecvTypeParams().Len() > 0 {
		return ""
	}
	if key := funcKey(fn); l.factsFor(key).Async || len(l.directives[key]) > 0 {
		return ""
	}
	name, ok := "", true
	ast.Inspect(d.Body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt, *ast.RangeStmt:
			// Deferred functions can change results. Loops over functions return differently.
			if r, isRange := n.(*ast.RangeStmt); isRange {
				if _, isFunc := core(l.info.TypeOf(r.X)).(*types.Signature); !isFunc {
					return true
				}
			}
			ok = false
		case *ast.ReturnStmt:
			if len(n.Results) == 2 && l.info.Types[n.Results[0]].IsNil() {
				return true // an error
			}
			version := ""
			if len(n.Results) == 1 {
				if call, isCall := ast.Unparen(n.Results[0]).(*ast.CallExpr); isCall && len(call.Args) == 1 {
					if callee := calledFunc(l.info, call); callee != nil {
						switch funcKey(callee) {
						case jsonPath + ".Marshal":
							version = "marshalV1"
						case jsonPath + "/v2.Marshal":
							version = "marshal"
						}
					}
				}
			}
			ok = ok && version != "" && (name == "" || name == version)
			name = version
		}
		return ok
	})
	if !ok {
		return ""
	}
	return name
}

// returnJSON lowers a return statement of a method for which marshalVersion is set.
func (l *lower) returnJSON(s *ast.ReturnStmt) ir.Expr {
	if len(s.Results) == 2 {
		// This throws the error.
		failed := &ir.Array{Elems: []ir.Expr{&ir.Array{}, l.expr(s.Results[1])}}
		return &ir.Call{Fun: &ir.Polyfill{Name: "marshalJSON"}, Args: []ir.Expr{failed}}
	}
	y := ast.Unparen(s.Results[0]).(*ast.CallExpr).Args[0]
	c := &ir.Codec{V1: l.fn.marshal == "marshalV1"}
	defer l.reportCodec(c, true, y)
	value := l.marshaled(y)
	if ref, ok := value.(*ir.LocalRef); ok {
		return l.encode(c, ref, l.info.TypeOf(y), y)
	}
	local := &ir.Local{Name: "v"}
	ref := &ir.LocalRef{Local: local}
	v := l.encode(c, ref, l.info.TypeOf(y), y)
	if v == ir.Expr(ref) {
		return value
	}
	if call, ok := v.(*ir.Call); ok && len(call.Args) > 0 && call.Args[0] == ir.Expr(ref) {
		if _, ok := call.Fun.(*ir.JSON); ok {
			call.Args[0] = value
			return call
		}
	}
	l.emit(&ir.Declare{Locals: []*ir.Local{local}, Inits: []ir.Expr{value}})
	return v
}

// wrapJSON declares a method for which marshalVersion is set. f has its code.
func (l *lower) wrapJSON(d *ast.FuncDecl, fn *types.Func, ctx *funcCtx, f *ir.Func, blank bool) {
	sym := l.sym(l.src.path, recvNamed(fn).Obj().Name()+"_toJSON", ir.SymFunc, false)
	x := &ir.Local{Name: "x"}
	marshal := &ir.Call{Fun: &ir.Polyfill{Name: ctx.marshal}, Args: []ir.Expr{&ir.LocalRef{Local: x}, &ir.SymRef{Sym: sym}}}
	method := &ir.Func{Params: []*ir.Local{x}, Body: []ir.Stmt{&ir.Return{X: marshal}}}
	l.pkg.decls = append(l.pkg.decls,
		&ir.Decl{Sym: l.funcSym(fn), Name: ctx.name, Type: ctx.sig, NamePos: d.Name.Pos(), Pos: d.Pos(), Line: l.line(d.Pos()), Func: method, BlankBefore: blank},
		&ir.Decl{Sym: sym, Name: ctx.name, Type: ctx.sig, NamePos: d.Name.Pos(), Pos: d.Pos(), Line: l.line(d.Pos()), Func: f, BlankBefore: true})
}

// decodeInto sets the given fields of the struct m from the object v.
func (l *lower) decodeInto(c *ir.Codec, m ir.Expr, v *ir.Local, fields []*jsonField, n ast.Node) []ir.Stmt {
	var out []ir.Stmt
	for _, field := range fields {
		t := field.Type()
		target := &ir.Member{X: m, Name: field.Name()}
		if field.key == "" {
			out = append(out, l.decodeEmbedded(c, target, v, field, n)...)
			continue
		}
		in := ir.Expr(&ir.Member{X: &ir.LocalRef{Local: v}, Name: field.key})
		if inherited[field.key] {
			in = &ir.Cond{Test: hasOwn(&ir.LocalRef{Local: v}, &ir.StrLit{Value: field.key}), A: in, B: &ir.Undefined{}}
		}
		x := l.decode(c, &oldValue{target, false}, in, t, n)
		if l.structType(t) != nil && !l.typeInfo(t).Ref {
			out = append(out, &ir.ExprStmt{X: x}) // it changes the struct
			continue
		}
		set := ir.Stmt(&ir.Assign{Op: "=", Target: target, X: x})
		switch t.Underlying().(type) {
		case *types.Pointer, *types.Slice, *types.Map, *types.Interface: // null can set them to nil
			set = &ir.If{Cond: &ir.Binary{Op: "!==", X: in, Y: &ir.Undefined{}}, Then: []ir.Stmt{set}}
		}
		out = append(out, set)
	}
	return out
}

// decodeEmbedded sets the fields of target, an embedded struct, from the object v. As in Go,
// a nil pointer stays nil if v has none of the fields.
func (l *lower) decodeEmbedded(c *ir.Codec, target ir.Expr, v *ir.Local, field *jsonField, n ast.Node) []ir.Stmt {
	elem, isPtr := deref(field.Type())
	var body []ir.Stmt
	if field.whole {
		x := l.callDecoder(c, elem, &oldValue{target, isPtr}, &ir.LocalRef{Local: v}, n)
		if !isPtr {
			return []ir.Stmt{&ir.ExprStmt{X: x}}
		}
		body = []ir.Stmt{&ir.Assign{Op: "=", Target: target, X: x}}
	} else {
		body = l.decodeInto(c, target, v, field.fields, n)
		if !isPtr {
			return body
		}
		body = slices.Insert(body, 0, ir.Stmt(&ir.Assign{Op: "??=", Target: target, X: l.zero(elem, n)}))
	}
	keys, own := &ir.Array{}, false
	for _, f := range allFields(field.fields) {
		keys.Elems = append(keys.Elems, &ir.StrLit{Value: f.key})
		own = own || inherited[f.key]
	}
	has := func(key ir.Expr) ir.Expr {
		if own {
			return hasOwn(&ir.LocalRef{Local: v}, key)
		}
		return &ir.Binary{Op: "in", X: key, Y: &ir.LocalRef{Local: v}}
	}
	cond := has(keys.Elems[0])
	if len(keys.Elems) > 1 {
		k := &ir.Local{Name: "k"}
		cond = &ir.Call{Fun: &ir.Member{X: keys, Name: "some"}, Args: []ir.Expr{arrow(has(&ir.LocalRef{Local: k}), k)}}
	}
	return []ir.Stmt{&ir.If{Cond: cond, Then: body}}
}

// encodeEmbedded returns the properties for the fields of the embedded struct x.
func (l *lower) encodeEmbedded(c *ir.Codec, x ir.Expr, field *jsonField, n ast.Node) []ir.Prop {
	elem, isPtr := deref(field.Type())
	var v ir.Expr
	if field.whole {
		ref := l.codec(c, elem, true, n)
		v = &ir.Call{Fun: ref, Args: append([]ir.Expr{x}, l.codecArgs(c, ref, elem, n)...)}
	} else {
		props := l.encodeProps(c, x, field.fields, n)
		if !isPtr {
			return props
		}
		v = &ir.Object{Props: props}
	}
	if isPtr {
		v = &ir.Binary{Op: "&&", X: x, Y: v}
	}
	return []ir.Prop{{Value: &ir.Spread{X: v}}}
}

// encodeFields makes a plain object from the struct x. JSON.stringify leaves out
// properties that are undefined.
func (l *lower) encodeFields(c *ir.Codec, x ir.Expr, s *types.Struct, n ast.Node) ir.Expr {
	return &ir.Object{Props: l.encodeProps(c, x, jsonFields(c, s), n)}
}

func (l *lower) encodeProps(c *ir.Codec, x ir.Expr, fields []*jsonField, n ast.Node) []ir.Prop {
	var out []ir.Prop
	for _, field := range fields {
		t := field.Type()
		in := &ir.Member{X: x, Name: field.Name()}
		if field.key == "" {
			out = append(out, l.encodeEmbedded(c, in, field, n)...)
			continue
		}
		v := l.encode(c, in, t, n)
		empty, zero := slices.Contains(field.opts, "omitempty"), slices.Contains(field.opts, "omitzero")
		switch {
		case typeParam(t) != nil && (zero || empty && c.V1):
			v = c.Problem("the option " + field.opts[0] + " in the JSON tag of a field whose type is a type parameter")
		case empty && c.V1:
			v = l.omitFalse(v, in, t)
		case empty && !isTime(t):
			v = omitEmpty(c, v, in, t)
		}
		if zero && typeParam(t) == nil {
			v = l.omitZero(c, v, in, t, empty, n)
		}
		out = append(out, ir.Prop{Name: field.key, Value: v})
	}
	return out
}

// ifSet returns the part of v, which encodes a pointer or map, for values that are not nil.
func ifSet(v ir.Expr) ir.Expr {
	if cond, ok := v.(*ir.Cond); ok {
		if _, ok := cond.A.(*ir.Null); ok {
			return cond.B
		}
	}
	return v
}

// omitNil makes v, which encodes a pointer, undefined if the pointer is nil.
func omitNil(v ir.Expr) ir.Expr {
	if set := ifSet(v); set != v {
		return &ir.Cond{Test: v.(*ir.Cond).Test, A: &ir.Undefined{}, B: set}
	}
	return &ir.Binary{Op: "??", X: v, Y: &ir.Undefined{}}
}

// orUndefined makes v, which encodes the basic value in, undefined if in is a zero value.
func orUndefined(v, in ir.Expr, t types.Type) ir.Expr {
	if jsonMethod(t, "Marshal") != "" { // the JSON of a zero value does not have to be empty
		return &ir.Cond{Test: in, A: v, B: &ir.Undefined{}}
	}
	return &ir.Binary{Op: "||", X: v, Y: &ir.Undefined{}}
}

// omitFalse does what the omitempty option does in encoding/json: it makes v, which encodes
// the field in, undefined if that is false, 0, nil, or has no elements.
func (l *lower) omitFalse(v, in ir.Expr, t types.Type) ir.Expr {
	if isTime(t) {
		return v
	}
	size := func(name string, optional bool) ir.Expr {
		return &ir.Cond{Test: &ir.Binary{Op: ">", X: &ir.Member{X: in, Name: name, Optional: optional}, Y: &ir.Lit{Text: "0"}}, A: v, B: &ir.Undefined{}}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		return orUndefined(v, in, t)
	case *types.Pointer:
		return omitNil(v)
	case *types.Map:
		v = ifSet(v)
		return size("size", true) // this also leaves out a nil map, since undefined > 0 is false
	case *types.Slice:
		return size("length", false)
	case *types.Array:
		if u.Len() == 0 {
			return &ir.Undefined{}
		}
	}
	return v
}

// omitZero makes v, which encodes the field in, undefined if in is a zero value, as the
// omitzero option does. empty is set if the field also has omitempty, which v already does.
func (l *lower) omitZero(c *ir.Codec, v, in ir.Expr, t types.Type, empty bool, n ast.Node) ir.Expr {
	isNil := &ir.Binary{Op: "==", X: in, Y: &ir.Null{}}
	_, isPtr := t.Underlying().(*types.Pointer)
	if elem, _ := deref(t); !isTime(elem) && methodOf(t, "IsZero") != "" {
		test := l.callMethod(c, "IsZero", t, in, func() ir.Expr { return l.toPtr(in, t) }, nil, n)
		if isPtr {
			test = &ir.Binary{Op: "||", X: isNil, Y: test}
			v = ifSet(v)
		}
		return &ir.Cond{Test: test, A: &ir.Undefined{}, B: v}
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if empty && (c.V1 || u.Info()&types.IsString != 0) {
			return v
		}
		return orUndefined(v, in, t)
	case *types.Pointer:
		if isTime(u.Elem()) {
			// Its method IsZero is also called for pointers.
			set := &ir.Binary{Op: "!==", X: l.deref(in, u.Elem()), Y: l.zero(u.Elem(), n)}
			return &ir.Cond{Test: &ir.Binary{Op: "&&", X: in, Y: set}, A: ifSet(v), B: &ir.Undefined{}}
		}
		if empty {
			return v
		}
		return omitNil(v)
	case *types.Map:
		if empty {
			return v
		}
		return &ir.Cond{Test: isNil, A: &ir.Undefined{}, B: ifSet(v)}
	case *types.Slice:
		if empty {
			return v
		}
	}
	test := l.notZero(c, in, t, n)
	if test == nil {
		return &ir.Undefined{}
	}
	return &ir.Cond{Test: test, A: v, B: &ir.Undefined{}}
}

// notZero returns a test for whether x is not the zero value of t, or nil if it always is.
func (l *lower) notZero(c *ir.Codec, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	if typeParam(t) != nil {
		return c.Problem("the omitzero option for a struct that contains a type parameter in JSON tags")
	}
	if isTime(t) {
		return &ir.Binary{Op: "!==", X: x, Y: l.zero(t, n)}
	}
	if s := l.structType(t); s != nil && !l.isJSValue(t) {
		var test ir.Expr
		for f := range s.Fields() {
			if f.Name() == "_" {
				continue
			}
			set := l.notZero(c, &ir.Member{X: x, Name: f.Name()}, f.Type(), n)
			if test == nil {
				test = set
			} else if set != nil {
				test = &ir.Binary{Op: "||", X: test, Y: set}
			}
		}
		return test
	}
	switch u := t.Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsFloat != 0 { // NaN is not a zero value
			return &ir.Binary{Op: "!==", X: x, Y: &ir.Lit{Text: "0"}}
		}
		return x
	case *types.Pointer, *types.Map, *types.Signature, *types.Chan:
		return x
	case *types.Interface: // could contain 0
		return &ir.Binary{Op: "!=", X: x, Y: &ir.Null{}}
	case *types.Array:
		item := &ir.Local{Name: "x"}
		set := l.notZero(c, &ir.LocalRef{Local: item}, u.Elem(), n)
		if set == nil || u.Len() == 0 {
			return nil
		}
		return &ir.Call{Fun: &ir.Member{X: x, Name: "some"}, Args: []ir.Expr{arrow(set, item)}}
	case *types.Slice: // whether it is nil is not known
		return c.Problem("the omitzero option for a slice, or a struct with one, in JSON tags (use omitempty for a slice)")
	}
	return c.Problem("the omitzero option for " + l.typeName(t) + " in JSON tags")
}

// omitEmpty makes v, which encodes the field in, undefined if it is null or an empty string,
// array, or object, as the omitempty option does in v2.
func omitEmpty(c *ir.Codec, v, in ir.Expr, t types.Type) ir.Expr {
	hasSize := func(name string) ir.Expr {
		// It is false for undefined, the size of a nil map.
		return &ir.Cond{Test: &ir.Binary{Op: ">", X: &ir.Member{X: in, Name: name, Optional: name == "size"}, Y: &ir.Lit{Text: "0"}}, A: v, B: &ir.Undefined{}}
	}
	if typeParam(t) != nil {
		return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
	}
	p, isPtr := t.Underlying().(*types.Pointer)
	if isPtr {
		t = p.Elem()
	}
	if m := jsonMethod(t, "Marshal"); m == "MarshalJSON" && !isTime(t) {
		return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
	} else if m != "" && !isTime(t) {
		return &ir.Binary{Op: "||", X: v, Y: &ir.Undefined{}}
	}
	if isTime(t) {
		if isPtr {
			return omitNil(v)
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
		always := slices.ContainsFunc(jsonFields(&ir.Codec{V1: c.V1}, u), func(f *jsonField) bool {
			return f.key != "" && !slices.Contains(f.opts, "omitempty") && !slices.Contains(f.opts, "omitzero")
		})
		if !always {
			return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
		}
	case *types.Pointer:
		return &ir.Call{Fun: &ir.Polyfill{Name: "omitEmpty"}, Args: []ir.Expr{v}}
	}
	if isPtr {
		return omitNil(v)
	}
	return v
}

// encode converts x, of type t, to a value for JSON.stringify. x can be used more
// than once.
func (l *lower) encode(c *ir.Codec, x ir.Expr, t types.Type, n ast.Node) ir.Expr {
	if tp := typeParam(t); tp != nil {
		if f, _ := l.tparamIndex(tp); f == nil {
			return c.Problem(localProblem)
		}
		return &ir.Call{Fun: l.hiddenLocal(tp, hiddenJSON("encode", c), ""), Args: []ir.Expr{x}}
	}
	if isTime(t) {
		date := &ir.NewExpr{Fun: &ir.Global{Name: "Date"}, Args: []ir.Expr{x}}
		return &ir.Call{Fun: &ir.Member{X: date, Name: "toISOString"}}
	}
	if m := jsonMethod(t, "Marshal"); jsonSignatures[m] != "" && !isInterface(t) {
		return l.encodeWith(c, m, x, t, n)
	} else if m != "" {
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
		v := l.encode(c, ref, elem, n)
		if v == ir.Expr(ref) {
			return list
		}
		return &ir.Call{Fun: &ir.Member{X: list, Name: "map"}, Args: []ir.Expr{arrow(v, item)}}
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
		ref := l.codec(c, t, true, n)
		return &ir.Call{Fun: ref, Args: append([]ir.Expr{x}, l.codecArgs(c, ref, t, n)...)}
	case *types.Pointer:
		return orNull(l.encode(c, l.deref(x, u.Elem()), u.Elem(), n))
	case *types.Slice:
		if isBase64(c, t) {
			return &ir.Call{Fun: &ir.Polyfill{Name: "toBase64"}, Args: []ir.Expr{x}}
		}
		return each(x, u.Elem())
	case *types.Array:
		if isBase64(c, t) {
			return &ir.Call{Fun: &ir.Polyfill{Name: "toBase64"}, Args: []ir.Expr{x}}
		}
		return each(x, u.Elem())
	case *types.Map:
		if !jsonKey(u) {
			break
		}
		if isDuration(c, u.Key()) {
			return c.Problem(durationProblem)
		}
		kv := &ir.Local{Name: "e"}
		at := func(i string) ir.Expr { return &ir.Index{X: &ir.LocalRef{Local: kv}, I: &ir.Lit{Text: i}} }
		key, value := at("0"), at("1")
		k := key
		if m := keyMethod(c, u.Key(), "Marshal"); jsonSignatures[m] != "" {
			k = l.encodeWith(c, m, key, u.Key(), n)
		} else if m != "" {
			return c.Problem("encoding JSON with " + m)
		}
		entries := x
		if v := l.encode(c, value, u.Elem(), n); v != value || k != key {
			entries = &ir.Call{Fun: &ir.Member{X: &ir.Global{Name: "Array"}, Name: "from"}, Args: []ir.Expr{x, &ir.Func{
				Params: []*ir.Local{kv}, OneLine: true, Body: []ir.Stmt{&ir.Return{X: &ir.Array{Elems: []ir.Expr{k, v}}}},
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
