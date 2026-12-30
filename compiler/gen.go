package compiler

import (
	"go/types"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
	"pkg.termer.net/esgo/compiler/internal/js"
)

// gen turns the IR of one package into a JavaScript module.
type gen struct {
	*program
	pkg       *loweredPkg
	path      string
	names     map[*ir.Sym]string
	imports   map[string]string // package path to namespace
	polyfills map[string]bool
	exports   []string                   // renamed exports
	crossRefs map[string]bool            // names that other modules use
	uses      map[string]map[string]bool // names of other modules that this one uses
	states    map[*ir.TypeInfo]string
	paths     map[string]string // package path to module
	bundle    *bundle           // or nil
	chunk     *chunk            // of the bundle
}

// name returns how this module refers to a package-level name.
func (g *gen) name(s *ir.Sym) string {
	if s.Pkg == g.pkg.path {
		return g.names[s]
	}
	return g.refer(s.Pkg, s.Name)
}

// refer returns how this module refers to a name that no ir.Sym may exist for.
func (g *gen) refer(pkg, name string) string {
	if g.chunk != nil {
		return g.chunk.refer(g, pkg, name)
	}
	if pkg == g.pkg.path {
		return name
	}
	return g.imports[pkg] + "." + name
}

// referTo is like refer, but returns an expression.
func (g *gen) referTo(pkg, name string) js.Expr {
	first, second, ok := strings.Cut(g.refer(pkg, name), ".")
	if ok {
		return js.Member{X: js.Ident{Name: first}, Name: second}
	}
	return js.Ident{Name: first}
}

func (g *gen) ident(s *ir.Sym) js.Expr {
	if s.Pkg == g.pkg.path {
		return js.Ident{Name: g.names[s]}
	}
	return g.referTo(s.Pkg, s.Name)
}

func (g *gen) polyfill(name string) js.Expr {
	g.polyfills[name] = true
	if g.chunk != nil {
		name = g.chunk.refer(g, "", name)
	}
	return js.Ident{Name: name}
}

func (g *gen) exprs(list []ir.Expr) []js.Expr {
	out := make([]js.Expr, len(list))
	for i, e := range list {
		out[i] = g.expr(e)
	}
	return out
}

func (g *gen) list(list []ir.Expr, layout ir.Layout) js.List {
	return js.List{Items: g.exprs(list), NL: layout.NL, Close: layout.Close}
}

func (g *gen) local(l *ir.Local) string {
	if l.JS == "" {
		return js.SafeName(l.Name)
	}
	return l.JS
}

// localIdent returns the name of a local variable where it is declared.
func (g *gen) localIdent(l *ir.Local) js.Ident {
	id := js.Ident{Loc: js.Loc{At: int(l.Pos)}, Name: g.local(l)}
	if l.Pos.IsValid() && l.Name != id.Name {
		id.Orig = l.Name
	}
	return id
}

func (g *gen) expr(e ir.Expr) js.Expr {
	x := g.exprFrom(e)
	if o, ok := g.origin(e); ok {
		x = js.WithLoc(x, int(o.pos))
		if c, ok := x.(js.Call); ok && !c.New {
			c.FunAt = int(o.fun)
			x = c
		}
	}
	return x
}

func (g *gen) exprFrom(e ir.Expr) js.Expr {
	switch e := e.(type) {
	case nil:
		return nil
	case *ir.Lit:
		return js.Lit{Text: e.Text}
	case *ir.StrLit:
		return js.Str{Value: e.Value}
	case *ir.Null:
		return js.Ident{Name: "null"}
	case *ir.Undefined:
		return js.Ident{Name: "undefined"}
	case *ir.LocalRef:
		id := g.localIdent(e.Local)
		id.Loc = js.Loc{} // this is not where it is declared
		return id
	case *ir.SymRef:
		if x := g.inlined(e.Sym); x != nil {
			return g.expr(x)
		}
		return g.ident(e.Sym)
	case *ir.Global:
		return js.Ident{Name: e.Name}
	case *ir.Polyfill:
		return g.polyfill(e.Name)
	case *ir.Binary:
		return js.Binary{Op: e.Op, X: g.expr(e.X), Y: g.expr(e.Y)}
	case *ir.OmitZero:
		switch {
		case e.JS:
			return g.expr(e.X)
		case e.Map:
			return js.Call{Fun: g.polyfill("optionalObject"), Args: js.Args(g.expr(e.X))}
		}
		return g.expr(&ir.Binary{Op: "||", X: e.X, Y: &ir.Undefined{}})
	case *ir.Unary:
		return js.Unary{Op: e.Op, X: g.expr(e.X)}
	case *ir.Cond:
		return js.Cond{Test: g.expr(e.Test), A: g.expr(e.A), B: g.expr(e.B)}
	case *ir.IntDiv:
		return js.Call{Fun: js.Member{X: js.Ident{Name: "Math"}, Name: "trunc"}, Args: js.Args(js.Binary{Op: "/", X: g.expr(e.X), Y: g.divisor(e.Y)})}
	case *ir.IntRem:
		return js.Binary{Op: "%", X: g.expr(e.X), Y: g.divisor(e.Y)}
	case *ir.Shift:
		return g.shift(e)
	case *ir.Fits32:
		if !g.cfg.Development {
			return g.expr(e.X)
		}
		name := "int32"
		if e.Unsigned {
			name = "uint32"
		}
		return js.Call{Fun: g.polyfill(name), Args: js.Args(g.expr(e.X))}
	case *ir.Bits64:
		return g.bitwise64(e)
	case *ir.StoredByte:
		if g.cfg.Development {
			return js.Call{Fun: g.polyfill("byte"), Args: js.Args(g.expr(e.X))}
		}
		return js.Call{Fun: js.Member{X: js.Ident{Name: "Math"}, Name: "min"}, Args: js.Args(g.expr(e.X), js.Lit{Text: "255"})}
	case *ir.Member:
		return js.Member{X: g.expr(e.X), Name: e.Name, Optional: e.Optional}
	case *ir.Index:
		x, i := g.expr(e.X), g.expr(e.I)
		if e.Checked && g.cfg.Development && repeats(e.X) {
			i = js.Call{Fun: g.polyfill("at"), Args: js.Args(i, js.Member{X: x, Name: "length"})}
		}
		return js.Index{X: x, I: i}
	case *ir.Bounded:
		i := g.expr(e.I)
		if g.cfg.Development && repeats(e.X) {
			i = js.Call{Fun: g.polyfill("at"), Args: js.Args(i, js.Member{X: g.expr(e.X), Name: "length"})}
		}
		return i
	case *ir.Call:
		if s, ok := constantChar(e); ok {
			return js.Str{Value: s}
		}
		return js.Call{Fun: g.expr(e.Fun), Args: g.list(e.Args, e.Layout)}
	case *ir.NewExpr:
		return js.Call{Fun: g.expr(e.Fun), Args: js.Args(g.exprs(e.Args)...), New: true}
	case *ir.IfaceCall:
		return js.Call{Fun: js.Member{X: g.expr(e.X), Name: e.Name}, Args: g.list(e.Args, e.Layout)}
	case *ir.Await:
		return js.Unary{Op: "await", X: g.expr(e.X)}
	case *ir.Spread:
		return js.Spread{X: g.expr(e.X)}
	case *ir.Array:
		return js.Array{List: g.list(e.Elems, e.Layout)}
	case *ir.Object:
		var o js.Object
		for _, p := range e.Props {
			o.Props = append(o.Props, js.Prop{Name: p.Name, Value: g.expr(p.Value)})
		}
		return o
	case *ir.Construct:
		return g.construct(e.Type, g.exprs(e.Fields), e.Layout)
	case *ir.Copy:
		return g.copy(e.X, e.Type)
	case *ir.Equal:
		x, y := g.expr(e.X), g.expr(e.Y)
		if !g.argsMatter(e.Of, true) || repeats(e.X) && repeats(e.Y) {
			return g.equal(e.Of, x, y)
		}
		a, b := js.Ident{Name: "a"}, js.Ident{Name: "b"}
		return js.Call{Fun: js.Arrow{Params: []js.Param{{Name: "a"}, {Name: "b"}}, Expr: g.equal(e.Of, a, b)}, Args: js.Args(x, y)}
	case *ir.Box:
		return js.Object{Props: []js.Prop{{Name: "v", Value: g.expr(e.X)}}}
	case *ir.ToPtr:
		if name := ptrPolyfill(e); name != "" {
			return js.Call{Fun: g.polyfill(name), Args: js.Args(g.expr(e.X), g.expr(e.Boxed))}
		}
		return g.ifBoxed(e.Boxed, &ir.Box{X: e.X}, e.X)
	case *ir.Deref:
		if name := ptrPolyfill(e); name != "" {
			return js.Call{Fun: g.polyfill(name), Args: js.Args(g.expr(e.X), g.expr(e.Boxed))}
		}
		return g.ifBoxed(e.Boxed, &ir.Member{X: e.X, Name: "v"}, e.X)
	case *ir.FieldPtr:
		return js.Object{Props: []js.Prop{{Name: "v", Value: g.expr(e.X), Accessor: true}}}
	case *ir.ToIface:
		if e.Type.Struct == nil && e.Type.Emit {
			return js.Call{Fun: g.ident(e.Type.Sym), Args: js.Args(g.expr(e.X)), New: true}
		}
		return g.expr(e.X)
	case *ir.TypeTest:
		return g.typeTest(e)
	case *ir.JSArg:
		x := g.expr(e.X)
		if !g.cfg.Development {
			return x
		}
		if e.Entries {
			x = js.Array{List: js.Args(js.Spread{X: x})}
		}
		return js.Call{Fun: g.polyfill("noMaps"), Args: js.Args(x)}
	case *ir.TypeAssert:
		if g.cfg.Development {
			return js.Call{Fun: g.polyfill("assertType"), Args: js.Args(g.expr(e.X), g.expr(e.Test), js.Str{Value: e.Name})}
		}
		return g.expr(e.X)
	case *ir.JSON:
		return g.ident(e.Codec().Decl.Sym)
	case *ir.Dyn:
		return g.dyn(e)
	case *ir.Func:
		a := js.Arrow{Params: g.params(e), Async: e.Async, OneLine: e.OneLine}
		if ret, ok := single(e.Body).(*ir.Return); ok && e.OneLine && ret.X != nil {
			a.Expr = g.expr(ret.X)
			return a
		}
		a.Body = g.stmts(e.Body)
		return a
	}
	panic("esgo: cannot generate this expression")
}

func single(body []ir.Stmt) ir.Stmt {
	if len(body) == 1 {
		return body[0]
	}
	return nil
}

func (g *gen) divisor(y ir.Expr) js.Expr {
	x := g.expr(y)
	if _, isLit := y.(*ir.Lit); g.cfg.Development && !isLit {
		return js.Call{Fun: g.polyfill("divisor"), Args: js.Args(x)}
	}
	return x
}

// repeats reports whether an expression can be generated twice.
func repeats(e ir.Expr) bool {
	switch e := e.(type) {
	case *ir.LocalRef, *ir.SymRef, *ir.Global:
		return true
	case *ir.Member:
		return !e.Optional && repeats(e.X)
	}
	return false
}

// ifBoxed chooses a form for a pointer to a type parameter.
func (g *gen) ifBoxed(boxed, yes, no ir.Expr) js.Expr {
	if b, ok := isBool(boxed); ok && b {
		return g.expr(yes)
	} else if ok {
		return g.expr(no)
	}
	return js.Cond{Test: g.expr(boxed), A: g.expr(yes), B: g.expr(no)}
}

// isBool returns the value of x if it is true or false.
func isBool(x ir.Expr) (value, ok bool) {
	lit, _ := x.(*ir.Lit)
	if lit == nil || lit.Text != "true" && lit.Text != "false" {
		return false, false
	}
	return lit.Text == "true", true
}

// ptrPolyfill returns the polyfill that n needs, if any. Expressions that can be
// evaluated twice do not need one.
func ptrPolyfill(n any) string {
	var x, boxed ir.Expr
	name := ""
	switch n := n.(type) {
	case *ir.ToPtr:
		x, boxed, name = n.X, n.Boxed, "toPtr"
	case *ir.Deref:
		x, boxed, name = n.X, n.Boxed, "getPtr"
	case *ir.SetPtr:
		boxed, name = n.Boxed, "setPtr"
	}
	if _, known := isBool(boxed); known || x != nil && (repeats(x) || isConstant(x)) {
		return ""
	}
	return name
}

func (g *gen) params(f *ir.Func) []js.Param {
	out := make([]js.Param, len(f.Params))
	for i, p := range f.Params {
		id := g.localIdent(p)
		out[i] = js.Param{Loc: id.Loc, Name: id.Name, Orig: id.Orig, Rest: f.Rest && i == len(f.Params)-1}
	}
	return out
}

// constantChar returns the string that String.fromCharCode or String.fromCodePoint
// makes from a constant, which is often only known after inlining.
func constantChar(call *ir.Call) (string, bool) {
	m, ok := call.Fun.(*ir.Member)
	if !ok || len(call.Args) != 1 || m.Name != "fromCharCode" && m.Name != "fromCodePoint" {
		return "", false
	}
	str, ok := m.X.(*ir.Global)
	if !ok || str.Name != "String" {
		return "", false
	}
	lit, ok := call.Args[0].(*ir.Lit)
	if !ok {
		return "", false
	}
	// Larger ones could be surrogates, which a Go string cannot hold.
	c, err := strconv.ParseUint(lit.Text, 10, 16)
	if err != nil || c >= 0xd800 {
		return "", false
	}
	return string(rune(c)), true
}

func (g *gen) construct(ti *ir.TypeInfo, fields []js.Expr, layout ir.Layout) js.Expr {
	if ti.Emit {
		var args []js.Expr
		for i, f := range fields {
			if ti.Struct.Field(i).Name() != "_" {
				args = append(args, f)
			}
		}
		return js.Call{Fun: g.ident(ti.Sym), Args: js.List{Items: args, NL: layout.NL, Close: layout.Close}, New: true}
	}
	o := js.Object{NL: layout.NL, Close: layout.Close}
	for i, f := range fields {
		if name := ti.Struct.Field(i).Name(); name != "_" {
			o.Props = append(o.Props, js.Prop{Name: name, Value: f})
		}
	}
	return o
}

// hasCopiedFields reports whether copying a struct must also copy its fields.
func (p *program) hasCopiedFields(s *types.Struct) bool {
	for f := range s.Fields() {
		if f.Name() != "_" && p.copied(f.Type()) {
			return true
		}
	}
	return false
}

// usesCopyFunc reports whether to copy with a generated function.
func (p *program) usesCopyFunc(t types.Type, x ir.Expr) bool {
	ti := p.typeInfo(t)
	if ti.Sym == nil || ti.External || p.argsMatter(t, false) {
		return false
	}
	return ti.Emit || x != nil && !repeats(x) && p.hasCopiedFields(ti.Struct)
}

// markCopy records the copy functions that copying a value needs.
func pushes(s *ir.Append) bool {
	return s.Push && len(s.Elems) > 0 && (s.Owner == nil || !s.Owner.Copied)
}

func (pr *pruner) markCopy(x ir.Expr, t types.Type) {
	if a, ok := t.Underlying().(*types.Array); ok {
		if pr.copied(a.Elem()) {
			pr.markCopy(&ir.LocalRef{}, a.Elem())
		}
		return
	}
	ti := pr.typeInfo(t)
	ti.Copied = true
	s := pr.structType(t)
	if pr.usesCopyFunc(t, x) {
		if ti.NeedCopy {
			return
		}
		ti.NeedCopy = true
		x = &ir.LocalRef{}
		s = ti.Struct
	}
	for f := range s.Fields() {
		if f.Name() != "_" && pr.copied(f.Type()) {
			pr.markCopy(x, f.Type())
		}
	}
}

func (g *gen) copy(x ir.Expr, t types.Type) js.Expr {
	if a, ok := t.Underlying().(*types.Array); ok {
		if !g.copied(a.Elem()) {
			return js.Array{List: js.Args(js.Spread{X: g.expr(x)})}
		}
		item := &ir.Local{Name: "x"}
		return js.Call{Fun: js.Member{X: g.expr(x), Name: "map"}, Args: js.Args(js.Arrow{
			Params: []js.Param{{Name: "x"}}, Expr: g.copy(&ir.LocalRef{Local: item}, a.Elem()),
		})}
	}
	ti := g.typeInfo(t)
	s := g.structType(t)
	if g.usesCopyFunc(t, x) {
		return js.Call{Fun: g.helper(ti, "copy"), Args: js.Args(g.expr(x))}
	}
	if !repeats(x) && (ti.Emit || g.hasCopiedFields(s)) {
		return js.Call{Fun: js.Arrow{Params: []js.Param{{Name: "x"}}, Expr: g.copyFields(ti, s, &ir.LocalRef{Local: &ir.Local{Name: "x"}})}, Args: js.Args(g.expr(x))}
	}
	return g.copyFields(ti, s, x)
}

func (g *gen) copyFields(ti *ir.TypeInfo, s *types.Struct, x ir.Expr) js.Expr {
	if ti.Emit {
		var fields []js.Expr
		for f := range s.Fields() {
			fields = append(fields, g.copyField(f, x))
		}
		return g.construct(ti, fields, ir.Layout{})
	}
	o := js.Object{Props: []js.Prop{{Value: js.Spread{X: g.expr(x)}}}}
	for f := range s.Fields() {
		if f.Name() != "_" && g.copied(f.Type()) {
			o.Props = append(o.Props, js.Prop{Name: f.Name(), Value: g.copyField(f, x)})
		}
	}
	return o
}

func (g *gen) copyField(f *types.Var, x ir.Expr) js.Expr {
	m := &ir.Member{X: x, Name: f.Name()}
	if g.copied(f.Type()) {
		return g.copy(m, f.Type())
	}
	return g.expr(m)
}

// helper refers to a function generated for a type: Name_copy or Name_equal.
func (g *gen) helper(ti *ir.TypeInfo, kind string) js.Expr {
	return g.referTo(ti.Sym.Pkg, ti.Sym.Name+"_"+kind)
}

func (g *gen) equal(t types.Type, a, b js.Expr) js.Expr {
	if g.argsMatter(t, true) {
		return g.equalFields(g.structType(t), a, b)
	}
	return js.Call{Fun: g.helper(g.typeInfo(t), "equal"), Args: js.Args(a, b)}
}

func (g *gen) equalFields(s *types.Struct, x, y js.Expr) js.Expr {
	var out js.Expr
	for f := range s.Fields() {
		if f.Name() == "_" {
			continue
		}
		a, b := js.Expr(js.Member{X: x, Name: f.Name()}), js.Expr(js.Member{X: y, Name: f.Name()})
		var eq js.Expr
		switch {
		case g.structType(f.Type()) != nil:
			eq = g.equal(f.Type(), a, b)
		case isInterface(f.Type()):
			eq = js.Call{Fun: g.polyfill("equal"), Args: js.Args(a, b)}
		default:
			eq = js.Binary{Op: "===", X: a, Y: b}
		}
		if out == nil {
			out = eq
		} else {
			out = js.Binary{Op: "&&", X: out, Y: eq}
		}
	}
	if out == nil {
		return js.Lit{Text: "true"}
	}
	return out
}

func (g *gen) typeTest(e *ir.TypeTest) js.Expr {
	x := g.expr(e.X)
	switch {
	case e.Typeof != "":
		return js.Binary{Op: "===", X: js.Unary{Op: "typeof", X: x}, Y: js.Str{Value: e.Typeof}}
	case e.Class != nil:
		return js.Binary{Op: "instanceof", X: x, Y: g.expr(e.Class)}
	case e.Type != nil:
		return js.Binary{Op: "instanceof", X: x, Y: g.ident(e.Type.Sym)}
	}
	var out js.Expr
	for _, m := range e.Methods {
		name := m.Name
		if g.pruner.clash(m) {
			name = m.Sig
		}
		test := js.Binary{Op: "===", X: js.Unary{Op: "typeof", X: js.Member{X: x, Name: name, Optional: true}}, Y: js.Str{Value: "function"}}
		if out == nil {
			out = test
		} else {
			out = js.Binary{Op: "&&", X: out, Y: test}
		}
	}
	return out
}

func (g *gen) stmts(list []ir.Stmt) []js.Stmt {
	var out []js.Stmt
	for _, s := range list {
		out = append(out, g.stmt(s)...)
	}
	return out
}

func one(s []js.Stmt) js.Stmt {
	if len(s) != 1 {
		panic("esgo: expected one statement")
	}
	return s[0]
}

func (g *gen) stmt(s ir.Stmt) []js.Stmt {
	out := g.stmtFrom(s)
	if o, ok := g.origin(s); ok {
		for i := range out {
			out[i] = js.StmtWithLoc(out[i], int(o.pos))
		}
	}
	return out
}

func (g *gen) stmtFrom(s ir.Stmt) []js.Stmt {
	switch s := s.(type) {
	case *ir.Blank:
		return []js.Stmt{js.Blank{}}
	case *ir.Declare:
		var out []js.Stmt
		for i, l := range s.Locals {
			kind := "const"
			if l.Reassigned && !l.Boxed {
				kind = "let"
			}
			d := js.Declarator{Target: g.localIdent(l)}
			if s.Inits[i] != nil {
				d.Init = g.expr(s.Inits[i])
			}
			if n := len(out); n > 0 {
				if last := out[n-1].(js.VarDecl); last.Kind == kind {
					last.Decls = append(last.Decls, d)
					out[n-1] = last
					continue
				}
			}
			out = append(out, js.VarDecl{Kind: kind, Decls: []js.Declarator{d}})
		}
		return out
	case *ir.Destructure:
		kind := "const"
		for _, l := range s.Locals {
			if l != nil && l.Reassigned {
				kind = "let"
			}
		}
		return []js.Stmt{js.VarDecl{Kind: kind, Decls: []js.Declarator{{Target: g.pattern(s.Locals), Init: g.expr(s.X)}}}}
	case *ir.Assign:
		return []js.Stmt{js.Assign{Op: s.Op, X: g.expr(s.Target), Y: g.expr(s.X)}}
	case *ir.AssignTuple:
		var items []js.Expr
		for _, t := range s.Targets {
			items = append(items, g.expr(t))
		}
		return []js.Stmt{js.Assign{Op: "=", X: js.Array{List: js.Args(items...)}, Y: g.expr(s.X)}}
	case *ir.SetPtr:
		if boxed, ok := isBool(s.Boxed); ok && boxed {
			return g.stmtFrom(&ir.Assign{Op: "=", Target: &ir.Member{X: s.Ptr, Name: "v"}, X: s.X})
		} else if ok {
			return g.stmtFrom(&ir.Replace{Target: s.Ptr, X: s.X})
		}
		return []js.Stmt{js.ExprStmt{X: js.Call{Fun: g.polyfill(ptrPolyfill(s)), Args: js.Args(g.expr(s.Ptr), g.expr(s.X), g.expr(s.Boxed))}}}
	case *ir.Replace:
		return []js.Stmt{js.ExprStmt{X: js.Call{
			Fun: js.Member{X: js.Ident{Name: "Object"}, Name: "assign"}, Args: js.Args(g.expr(s.Target), g.expr(s.X)),
		}}}
	case *ir.IncDec:
		return []js.Stmt{js.Update{Op: s.Op, X: g.expr(s.X)}}
	case *ir.ExprStmt:
		if d, ok := s.X.(*ir.Dyn); ok {
			if block, ok := g.dynBlock(d); ok {
				return []js.Stmt{block}
			}
		}
		return []js.Stmt{js.ExprStmt{X: g.expr(s.X)}}
	case *ir.Append:
		elems := g.exprs(s.Elems)
		if pushes(s) {
			if spread, ok := s.Elems[0].(*ir.Spread); ok {
				// Passing many elements as arguments can overflow the stack.
				return []js.Stmt{js.ExprStmt{X: js.Call{Fun: g.polyfill("pushAll"), Args: js.Args(g.expr(s.Slice), g.expr(spread.X))}}}
			}
			return []js.Stmt{js.ExprStmt{X: js.Call{Fun: js.Member{X: g.expr(s.Slice), Name: "push"}, Args: js.Args(elems...)}}}
		}
		return []js.Stmt{js.Assign{Op: "=", X: g.expr(s.Target), Y: js.Array{List: js.Args(append([]js.Expr{js.Spread{X: g.expr(s.Slice)}}, elems...)...)}}}
	case *ir.If:
		if len(s.Else) == 0 && g.never(s.Cond) {
			return nil
		}
		return []js.Stmt{js.If{Cond: g.expr(s.Cond), Then: g.stmts(s.Then), Else: g.stmts(s.Else)}}
	case *ir.For:
		if s.Init == nil && s.Post == nil && s.Cond != nil {
			return []js.Stmt{js.While{Cond: g.expr(s.Cond), Body: g.stmts(s.Body)}}
		}
		out := js.For{Body: g.stmts(s.Body)}
		if s.Init != nil {
			init := g.stmt(s.Init)
			if len(init) > 1 {
				// A loop can only declare one kind of variable.
				var d js.VarDecl
				d.Kind = "let"
				for _, v := range init {
					d.Decls = append(d.Decls, v.(js.VarDecl).Decls...)
				}
				init = []js.Stmt{d}
			}
			out.Init = one(init)
		}
		if s.Cond != nil {
			out.Cond = g.expr(s.Cond)
		}
		if s.Post != nil {
			out.Post = one(g.stmt(s.Post))
		}
		return []js.Stmt{out}
	case *ir.ForOf:
		out := js.ForOf{Kind: "const", X: g.expr(s.X), Await: s.Await, Body: g.stmts(s.Body)}
		for _, l := range s.Locals {
			if l.Reassigned {
				out.Kind = "let"
			}
		}
		if s.Tuple {
			out.Target = g.pattern(s.Locals)
		} else {
			out.Target = g.localIdent(s.Locals[0])
		}
		return []js.Stmt{out}
	case *ir.Switch:
		out := js.Switch{Tag: g.expr(s.Tag)}
		for i, c := range s.Cases {
			jc := js.Case{Values: g.exprs(c.Values), Body: g.stmts(c.Body)}
			if !c.Fallthrough && i < len(s.Cases)-1 && !leaves(jc.Body) {
				jc.Body = append(jc.Body, js.Branch{Kind: "break"})
			}
			jc.Block = len(declared(c.Body)) > 0
			out.Cases = append(out.Cases, jc)
		}
		return []js.Stmt{out}
	case *ir.Return:
		if s.X == nil {
			return []js.Stmt{js.Return{}}
		}
		return []js.Stmt{js.Return{X: g.expr(s.X)}}
	case *ir.Branch:
		return []js.Stmt{js.Branch{Kind: s.Kind, Label: s.Label}}
	case *ir.Labeled:
		body := g.stmt(s.Body)
		if len(body) != 1 {
			return append([]js.Stmt{}, body...)
		}
		return []js.Stmt{js.Labeled{Label: s.Label, Body: body[0]}}
	case *ir.Block:
		return []js.Stmt{js.Block{Body: g.stmts(s.Body)}}
	case *ir.Panic:
		return []js.Stmt{js.Throw{X: js.Call{Fun: g.polyfill("GoPanic"), Args: js.Args(g.expr(s.X)), New: true}}}
	case *ir.TryFinally:
		return []js.Stmt{js.Try{Body: g.stmts(s.Body), Finally: append([]js.Stmt{}, g.stmts(s.Finally)...)}}
	case *ir.DeferScope:
		list, state := js.Ident{Name: g.local(s.Defers)}, js.Ident{Name: g.local(s.State)}
		var try js.Stmt = js.Try{Body: g.stmts(s.Body), Var: "e", Catch: []js.Stmt{js.Assign{Op: "=", X: state, Y: js.Ident{Name: "e"}}}}
		if s.Label != "" {
			try = js.Labeled{Label: s.Label, Body: try}
		}
		var run js.Expr
		if s.Async {
			run = js.Unary{Op: "await", X: js.Call{Fun: g.polyfill("runDefersAsync"), Args: js.Args(list, state)}}
		} else {
			run = js.Call{Fun: g.polyfill("runDefers"), Args: js.Args(list, state)}
		}
		return []js.Stmt{
			js.VarDecl{Kind: "const", Decls: []js.Declarator{{Target: list, Init: js.Array{}}}},
			js.VarDecl{Kind: "let", Decls: []js.Declarator{{Target: state, Init: js.Ident{Name: "null"}}}},
			try,
			js.ExprStmt{X: run},
		}
	}
	panic("esgo: cannot generate this statement")
}

func leaves(body []js.Stmt) bool {
	if len(body) == 0 {
		return false
	}
	switch body[len(body)-1].(type) {
	case js.Return, js.Throw, js.Branch:
		return true
	}
	return false
}

func (g *gen) pattern(locals []*ir.Local) js.Expr {
	items := make([]js.Expr, len(locals))
	for i, l := range locals {
		if l != nil {
			items[i] = g.localIdent(l)
		}
	}
	for len(items) > 0 && items[len(items)-1] == nil {
		items = items[:len(items)-1]
	}
	return js.Array{List: js.Args(items...)}
}

func (g *gen) function(name string, f *ir.Func, export bool) js.Func {
	return js.Func{Name: name, Params: g.params(f), Body: g.stmts(f.Body), Async: f.Async, OneLine: f.OneLine, Export: export}
}

// tidy applies simplifications that need the whole function, after inlining.
func tidy(f *ir.Func) *ir.Func {
	return rewrite(f, func(x ir.Expr) ir.Expr {
		if f, ok := x.(*ir.Func); ok {
			f.Body = spliceLast(f)
		}
		return x
	}).(*ir.Func)
}

// spliceLast replaces a call to a function literal at the end of a function with
// the literal's body.
func spliceLast(f *ir.Func) []ir.Stmt {
	n := len(f.Body)
	if n == 0 {
		return f.Body
	}
	s, ok := f.Body[n-1].(*ir.ExprStmt)
	if !ok {
		return f.Body
	}
	call, ok := s.X.(*ir.Call)
	if !ok {
		return f.Body
	}
	inner, ok := call.Fun.(*ir.Func)
	if !ok {
		return f.Body
	}
	body, ok := (*lower)(nil).spliceCall(call, true)
	if !ok {
		return f.Body
	}
	f.OneLine = n == 1 && inner.OneLine
	return append(slices.Clone(f.Body[:n-1]), body...)
}

func firstElem(s *ir.Append) ir.Expr {
	if len(s.Elems) == 0 {
		return nil
	}
	return s.Elems[0]
}
