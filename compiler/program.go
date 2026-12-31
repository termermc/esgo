package compiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// program holds what is known about every package being compiled.
type program struct {
	*loader
	syms       map[string]*ir.Sym
	types      map[string]*ir.TypeInfo
	facts      map[string]*funcFacts
	directives map[string]map[string]bool
	methods    map[*types.Func]map[string]bool // directives of interface methods
	addrTypes  map[string]map[string]bool      // by package: types of fields and elements that it takes the address of
	created    []string                        // keys of new facts, while lowering a package
	lowered    []*loweredPkg                   // of this build, dependencies first
	diags      []Diagnostic
	pruner     *pruner
	// polyfillFiles holds generated polyfill files by which ones they export.
	polyfillFiles map[string]File
	hasEffects    map[string]bool // packages that do something when they are loaded
}

// loweredPkg is a package after lowering.
type loweredPkg struct {
	*source
	decls []*ir.Decl
	inits [][]ir.Stmt
	types []*ir.TypeInfo // in source order
	// origins says where IR nodes come from, by their address. It is nil if there
	// are no source maps.
	origins map[any]origin

	id       int   // different each time a package is lowered
	initRefs []any // what inits refer to
	typeRefs []*ir.TypeInfo
	tests    []*ir.TypeTest // for interfaces, set with typeRefs
	outputs  []*output      // generated modules, latest first
}

// funcFacts is what callers need to know about a function.
type funcFacts struct {
	Async bool
	// Effects is what it could change that belongs to its callers.
	Effects effects
	// WritesTo holds where it clearly changes a value that is not its own: the
	// index of a parameter, or one of the constants below.
	WritesTo map[int]token.Pos
	// Hidden lists the hidden arguments that a generic function needs.
	Hidden map[hiddenArg]bool
	// WritesParam holds the slice parameters whose elements it assigns.
	WritesParam map[int]bool
	// Stores and Compares hold type parameters whose values it stores or
	// compares, which it could not do correctly for structs.
	Stores, Compares, Boxes map[int]bool
	// Keeps holds parameters whose type is a type parameter, and that could be
	// used after the call. Callers copy structs that they pass there.
	Keeps map[int]bool
	// Parts says which results could be subslices.
	Parts []partValue
	// Tasks holds parameters that can be async functions.
	Tasks map[int]bool
	// Inline is the body to use at calls, for //js:inline functions.
	Inline *inlineBody
	// ToJSON is the function with the code of a MarshalJSON method. See marshalVersion.
	ToJSON *ir.Sym
	// CallsRecover is set if it calls recover directly.
	CallsRecover bool
}

const (
	toReceiver = -1
	toOuter    = -2 // a variable declared outside the function
)

type inlineBody struct {
	params []*ir.Local
	rest   bool
	stmt   ir.Stmt // one statement, or
	result ir.Expr // a result
}

// hiddenArg identifies a hidden argument: something about a type parameter.
type hiddenArg struct {
	param int
	kind  string // zero, type, method, json, encode, boxed, jsonv1, or encodev1
	name  string // method name
}

func (h hiddenArg) label() string {
	if h.kind == "method" {
		return h.name
	}
	return h.kind
}

// zeroArg returns the hidden argument that creates zero values of a type parameter. A JSON
// decoder does that too, if it gets nothing, so a function that has one needs no other.
func zeroArg(m map[hiddenArg]bool, param int) hiddenArg {
	for _, kind := range []string{"json", "jsonv1"} {
		if h := (hiddenArg{param, kind, ""}); m[h] {
			return h
		}
	}
	return hiddenArg{param, "zero", ""}
}

// sortedHidden returns the hidden arguments that callers pass.
func sortedHidden(m map[hiddenArg]bool) []hiddenArg {
	order := map[string]int{"zero": 0, "method": 1, "type": 2, "json": 3, "encode": 4, "boxed": 5, "jsonv1": 6, "encodev1": 7}
	return slices.SortedFunc(func(yield func(hiddenArg) bool) {
		for h := range m {
			if h.kind == "zero" && zeroArg(m, h.param) != h {
				continue
			}
			if !yield(h) {
				return
			}
		}
	}, func(a, b hiddenArg) int {
		if a.param != b.param {
			return a.param - b.param
		}
		if a.kind != b.kind {
			return order[a.kind] - order[b.kind]
		}
		return strings.Compare(a.name, b.name)
	})
}

func (p *program) sym(pkg, name string, kind ir.SymKind, exported bool) *ir.Sym {
	key := pkg + "." + name
	s := p.syms[key]
	if s == nil {
		s = &ir.Sym{Pkg: pkg, Name: name, Kind: kind, Exported: exported}
		p.syms[key] = s
	}
	// The declaration could have changed since the last build.
	s.Kind, s.Exported = kind, exported
	return s
}

func (p *program) factsFor(key string) *funcFacts {
	f := p.facts[key]
	if f == nil {
		f = &funcFacts{Hidden: map[hiddenArg]bool{}, WritesParam: map[int]bool{}, Stores: map[int]bool{}, Compares: map[int]bool{}, Boxes: map[int]bool{}, Keeps: map[int]bool{}, Tasks: map[int]bool{}}
		p.facts[key] = f
		p.created = append(p.created, key)
	}
	return f
}

// recvNamed returns the named type of a method's receiver.
func recvNamed(fn *types.Func) *types.Named {
	recv := fn.Signature().Recv()
	if recv == nil {
		return nil
	}
	t := types.Unalias(recv.Type())
	if ptr, ok := t.(*types.Pointer); ok {
		t = types.Unalias(ptr.Elem())
	}
	n, _ := t.(*types.Named)
	return n
}

func funcName(fn *types.Func) string {
	if n := recvNamed(fn); n != nil {
		return n.Obj().Name() + "_" + fn.Name()
	}
	return fn.Name()
}

func funcKey(fn *types.Func) string {
	fn = fn.Origin()
	if fn.Pkg() == nil {
		return fn.FullName()
	}
	return fn.Pkg().Path() + "." + funcName(fn)
}

func (p *program) funcSym(fn *types.Func) *ir.Sym {
	fn = fn.Origin()
	return p.sym(fn.Pkg().Path(), funcName(fn), ir.SymFunc, fn.Exported())
}

func (p *program) hasDirective(key, name string) bool { return p.directives[key][name] }

var knownDirectives = map[string]bool{"async": true, "sync": true, "inline": true, "ref": true, "typed": true, "polyfill": true, "readonly": true, "dynamic": true, "forbid": true}

// methodDirective reports whether an interface method has a directive.
func (p *program) methodDirective(fn *types.Func, name string) bool {
	return p.methods[fn.Origin()][name]
}

// typeDirectives returns the directives that have an effect on a type declaration.
func typeDirectives(obj types.Object) []string {
	if t, ok := obj.(*types.TypeName); !ok || t.IsAlias() {
		return nil
	}
	switch obj.Type().Underlying().(type) {
	case *types.Interface:
		return nil
	case *types.Signature:
		return []string{"async", "readonly", "typed"}
	case *types.Struct:
		return []string{"ref", "typed"}
	}
	return []string{"typed"}
}

// collectDirectives reads the //js: comments of a package.
func (l *loader) collectDirectives(s *source) {
	s.directives, s.methods = map[string]map[string]bool{}, map[*types.Func]map[string]bool{}
	errorf := func(pos token.Pos, format string, args ...any) {
		s.diags = append(s.diags, Diagnostic{Pos: l.fset.Position(pos), Message: fmt.Sprintf(format, args...)})
	}
	used := map[*ast.Comment]bool{}
	s.forbidden, s.marks = map[string]*forbidden{}, map[ast.Stmt]*forbidden{}
	dynamic := map[*ast.Comment]bool{}
	s.findImports(func(c *ast.Comment) { dynamic[c] = true }, errorf)
	add := func(set map[string]bool, allowed []string, groups ...*ast.CommentGroup) map[string]bool {
		for _, g := range groups {
			if g == nil {
				continue
			}
			for _, c := range g.List {
				text, ok := strings.CutPrefix(c.Text, "//js:")
				if !ok {
					continue
				}
				name, _, _ := strings.Cut(text, " ")
				if !slices.Contains(allowed, name) {
					continue // reported below, unless something else reads it
				}
				used[c] = true
				if set == nil {
					set = map[string]bool{}
				}
				set[name] = true
			}
		}
		return set
	}
	for _, f := range s.files {
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if fn, ok := s.info.Defs[d.Name].(*types.Func); ok {
					allowed := []string{"async", "sync", "inline", "readonly"}
					if d.Body == nil {
						allowed = []string{"async", "readonly", "polyfill"}
					}
					if set := add(nil, allowed, d.Doc); set != nil {
						s.directives[funcKey(fn)] = set
					}
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					ts, ok := spec.(*ast.TypeSpec)
					if !ok {
						continue
					}
					key := s.path + "." + ts.Name.Name
					allowed := typeDirectives(s.info.Defs[ts.Name])
					var set map[string]bool
					if len(d.Specs) == 1 {
						set = add(set, allowed, d.Doc)
					}
					if set = add(set, allowed, ts.Doc, ts.Comment); set != nil {
						s.directives[key] = set
					}
				}
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			it, ok := n.(*ast.InterfaceType)
			if !ok {
				return true
			}
			for _, m := range it.Methods.List {
				for _, name := range m.Names {
					if fn, ok := s.info.Defs[name].(*types.Func); ok {
						if set := add(nil, []string{"async", "readonly"}, m.Doc, m.Comment); set != nil {
							s.methods[fn] = set
						}
					}
				}
			}
			return true
		})
		l.collectForbidden(s, f, used)
		for _, g := range f.Comments {
			for _, c := range g.List {
				text, ok := strings.CutPrefix(c.Text, "//js:")
				if !ok {
					continue
				}
				name, _, _ := strings.Cut(text, " ")
				if !knownDirectives[name] {
					errorf(c.Pos(), "unknown directive //js:%s", name)
				} else if name == "dynamic" && !dynamic[c] || name != "dynamic" && !used[c] {
					errorf(c.Pos(), "//js:%s has no effect here", name)
				}
			}
		}
	}
}

func (p *program) errorf(pos token.Pos, format string, args ...any) {
	p.diags = append(p.diags, Diagnostic{Pos: p.fset.Position(pos), Message: fmt.Sprintf(format, args...)})
}

func isString(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func isInteger(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
}

func isFloat(t types.Type) bool {
	b, ok := t.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}

func isInterface(t types.Type) bool {
	if _, ok := types.Unalias(t).(*types.TypeParam); ok {
		return false
	}
	_, ok := t.Underlying().(*types.Interface)
	return ok
}

// core is like Underlying, but for a type parameter it returns the underlying
// type that all of its possible types share, if there is one.
func core(t types.Type) types.Type {
	tp := typeParam(t)
	if tp == nil {
		return t.Underlying()
	}
	var found types.Type
	same := true
	var visit func(t types.Type)
	visit = func(t types.Type) {
		switch u := t.Underlying().(type) {
		case *types.Interface:
			for e := range u.EmbeddedTypes() {
				visit(e)
			}
		case *types.Union:
			for term := range u.Terms() {
				visit(term.Type())
			}
		default:
			same = same && (found == nil || types.Identical(found, u))
			found = u
		}
	}
	visit(tp.Constraint())
	if found == nil || !same {
		return t.Underlying()
	}
	return found
}

func typeParam(t types.Type) *types.TypeParam {
	tp, _ := types.Unalias(t).(*types.TypeParam)
	return tp
}

func namedType(t types.Type) *types.Named {
	n, _ := types.Unalias(t).(*types.Named)
	return n
}

func deref(t types.Type) (types.Type, bool) {
	if p, ok := types.Unalias(t).(*types.Pointer); ok {
		return p.Elem(), true
	}
	return t, false
}

// isJSValue reports whether t is js.Value or is defined as it. Its values are
// bare JavaScript values.
func (p *program) isJSValue(t types.Type) bool {
	if typeParam(t) != nil || p.js == nil {
		return false
	}
	return types.Identical(t.Underlying(), p.js.Scope().Lookup("Value").Type().Underlying())
}

func (p *program) isJSType(t types.Type, name string) bool {
	n := namedType(t)
	return n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "syscall/js" && n.Obj().Name() == name
}

// isPromise reports whether t is a meta.Promise, which is a JavaScript promise.
func isPromise(t types.Type) bool {
	n := namedType(t)
	return n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == metaPath && n.Obj().Name() == "Promise"
}

// stdType returns esgo's version of a standard library type, or t itself.
func (p *program) stdType(t types.Type) types.Type {
	n := namedType(t)
	if n == nil || n.Obj().Pkg() == nil {
		return t
	}
	s := p.sources[n.Obj().Pkg().Path()]
	if s == nil || !s.std || s.types == n.Obj().Pkg() {
		return t
	}
	if obj, ok := s.types.Scope().Lookup(n.Obj().Name()).(*types.TypeName); ok {
		if n.TypeArgs().Len() == 0 {
			return obj.Type()
		}
	}
	return t
}

// structType returns the struct type underlying t, if its values are JavaScript
// objects that Go would copy.
func (p *program) structType(t types.Type) *types.Struct {
	if typeParam(t) != nil || p.isJSValue(t) || p.isJSType(t, "Func") || isPromise(t) {
		return nil
	}
	s, _ := p.stdType(t).Underlying().(*types.Struct)
	return s
}

// copied reports whether values of type t are copied when Go copies them.
func (p *program) copied(t types.Type) bool {
	if a, ok := t.Underlying().(*types.Array); ok && typeParam(t) == nil {
		_ = a
		return true
	}
	if p.structType(t) == nil {
		return false
	}
	return !p.typeInfo(t).Ref
}

// typeInfo returns the description of a struct type or a named type.
func (p *program) typeInfo(t types.Type) *ir.TypeInfo {
	t = p.stdType(t)
	n := namedType(t)
	key := ""
	if n != nil {
		n = n.Origin()
		obj := n.Obj()
		key = obj.Pkg().Path() + "." + obj.Name()
		if obj.Parent() != obj.Pkg().Scope() {
			number := 0 // declared in a function
			if s := p.sources[obj.Pkg().Path()]; s != nil {
				number = s.locals[obj]
			}
			key += "$" + itoa(number)
		}
	} else {
		key = types.TypeString(t.Underlying(), nil)
	}
	ti := p.types[key]
	if ti != nil && !ti.Stale {
		if n == nil {
			// The types of its fields could be from an older build.
			ti.Struct = t.Underlying().(*types.Struct)
		}
		return ti
	}
	if ti == nil {
		ti = &ir.TypeInfo{}
		p.types[key] = ti
	}
	// Other packages keep pointers to it, so it is updated in place.
	*ti = ir.TypeInfo{Named: n, Shape: key + " " + types.TypeString(t.Underlying(), nil)}
	if n == nil {
		ti.Struct = t.Underlying().(*types.Struct)
		return ti
	}
	obj := n.Obj()
	if p.structType(n) != nil {
		ti.Struct = n.Underlying().(*types.Struct)
	}
	ti.Sym = p.sym(obj.Pkg().Path(), strings.TrimPrefix(key, obj.Pkg().Path()+"."), ir.SymClass, obj.Exported() && obj.Parent() == obj.Pkg().Scope())
	ti.Pos = obj.Pos()
	ti.Ref = p.hasDirective(key, "ref")
	if s := p.sources[obj.Pkg().Path()]; s != nil {
		ti.External = s.external != ""
	}
	for m := range n.Methods() {
		if _, ok := types.Unalias(m.Signature().Recv().Type()).(*types.Pointer); ok {
			ti.PtrForm = true
		}
	}
	errType := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	ti.Typed = p.hasDirective(key, "typed") || types.Implements(n, errType) || types.Implements(types.NewPointer(n), errType)
	return ti
}

// wraps reports whether values of a concrete type are wrapped in interfaces.
func (p *program) wraps(t types.Type) bool {
	n := namedType(t)
	if n == nil || n.Obj().Pkg() == nil || isInterface(t) || typeParam(t) != nil || p.structType(t) != nil {
		return false
	}
	if p.isJSType(t, "Value") || p.isJSType(t, "Func") {
		return false
	}
	return n.NumMethods() > 0 || p.typeInfo(t).Typed
}

func constText(v constant.Value) (string, bool) {
	switch v.Kind() {
	case constant.Bool:
		return v.String(), true
	case constant.Int:
		return v.ExactString(), true
	case constant.Float:
		f, _ := constant.Float64Val(v)
		return formatFloat(f), true
	}
	return "", false
}
