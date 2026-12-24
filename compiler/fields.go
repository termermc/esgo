package compiler

import (
	"go/ast"
	"go/token"
	"go/types"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// fieldInfo finds the struct fields and package variables whose slices cannot be
// referred to from anywhere else. Appending to those can push to the array, where
// copying it each time would make a loop take quadratic time.
//
// Only unexported names are considered, since other packages could use the rest.
// That is the case if every value stored in the field is a new slice, and if
// nothing keeps the field's value. Copying the struct also shares it, which is
// only known for the whole program: see ir.Append.
type fieldInfo struct {
	info     *types.Info
	vars     varInfos
	funcs    map[*types.Func]*ast.FuncDecl
	fields   map[*types.Var]bool // the candidates
	shared   map[*types.Var]bool
	appended map[*types.Var]bool // appended to in place
	fresh    map[*types.Func]bool
}

func analyzeFields(s *source, vars varInfos) *fieldInfo {
	f := &fieldInfo{
		info: s.info, vars: vars, funcs: map[*types.Func]*ast.FuncDecl{}, fields: map[*types.Var]bool{},
		shared: map[*types.Var]bool{}, appended: map[*types.Var]bool{}, fresh: map[*types.Func]bool{},
	}
	unnamed := map[string]bool{} // fields of struct types without a name
	named := map[*ast.StructType]bool{}
	add := func(v *types.Var) {
		if _, ok := core(v.Type()).(*types.Slice); ok && (!v.Exported() || s.name == "main") {
			f.fields[v] = true
		}
	}
	for _, file := range s.files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				if fn, ok := f.info.Defs[n.Name].(*types.Func); ok {
					f.funcs[fn] = n
				}
			case *ast.TypeSpec:
				if st, ok := n.Type.(*ast.StructType); ok {
					named[st] = true
				}
			case *ast.StructType:
				for _, field := range n.Fields.List {
					for _, name := range field.Names {
						if v, ok := f.info.Defs[name].(*types.Var); !ok {
							continue
						} else if named[n] {
							add(v)
						} else {
							unnamed[v.Name()] = true
						}
					}
				}
			}
			return true
		})
	}
	for v := range vars {
		if v.Parent() == s.types.Scope() {
			add(v)
		}
	}
	// Go converts between struct types with the same fields implicitly.
	for v := range f.fields {
		if v.IsField() && unnamed[v.Name()] {
			f.shared[v] = true
		}
	}
	for _, file := range s.files {
		var stack []ast.Node
		ast.Inspect(file, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			f.visit(n, stack)
			stack = append(stack, n)
			return true
		})
	}
	return f
}

// place returns the candidate that e refers to.
func (f *fieldInfo) place(e ast.Expr) *types.Var {
	var v *types.Var
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		v, _ = f.info.Uses[e].(*types.Var)
	case *ast.SelectorExpr:
		v, _ = f.info.Uses[e.Sel].(*types.Var)
	}
	if v == nil || !f.fields[v.Origin()] {
		return nil
	}
	return v.Origin()
}

func (f *fieldInfo) isBuiltin(call *ast.CallExpr, names ...string) bool {
	id, ok := ast.Unparen(call.Fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := f.info.Uses[id].(*types.Builtin)
	if !ok {
		return false
	}
	for _, name := range names {
		if b.Name() == name {
			return true
		}
	}
	return false
}

func (f *fieldInfo) visit(n ast.Node, stack []ast.Node) {
	store := func(v *types.Var, rhs ast.Expr) {
		if v != nil && !f.isFresh(rhs) {
			f.shared[v] = true
		}
	}
	switch n := n.(type) {
	case *ast.CompositeLit:
		st, ok := core(f.info.TypeOf(n)).(*types.Struct)
		if !ok {
			return
		}
		for i, e := range n.Elts {
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				store(f.place(kv.Key), kv.Value)
			} else if v := st.Field(i).Origin(); f.fields[v] {
				store(v, e)
			}
		}
	case *ast.ValueSpec:
		for i, name := range n.Names {
			v, ok := f.info.Defs[name].(*types.Var)
			if !ok || !f.fields[v] || len(n.Values) == 0 {
				continue
			}
			if len(n.Values) == len(n.Names) {
				store(v, n.Values[i])
			} else {
				f.shared[v] = true
			}
		}
	case *ast.AssignStmt:
		for i, lhs := range n.Lhs {
			v := f.place(lhs)
			if v == nil {
				continue
			}
			if len(n.Lhs) != len(n.Rhs) {
				f.shared[v] = true
				continue
			}
			store(v, n.Rhs[i])
			if call, ok := ast.Unparen(n.Rhs[i]).(*ast.CallExpr); ok && f.isBuiltin(call, "append") && f.sameSlice(lhs, call.Args[0]) {
				f.appended[v] = true
			}
		}
	case *ast.CallExpr:
		// A conversion between struct types keeps the slices in it.
		if tv := f.info.Types[n.Fun]; tv.IsType() {
			t := tv.Type
			if p, ok := deref(t); ok {
				t = p
			}
			from := f.info.TypeOf(n.Args[0])
			if p, ok := deref(from); ok {
				from = p
			}
			for _, t := range []types.Type{t, from} {
				if st, ok := t.Underlying().(*types.Struct); ok {
					for v := range st.Fields() {
						f.shared[v.Origin()] = true
					}
				}
			}
		}
	case *ast.SelectorExpr:
		if v := f.place(n); v != nil && !f.usedInPlace(n, stack) {
			f.shared[v] = true
		}
	case *ast.Ident:
		if len(stack) > 0 {
			if sel, ok := stack[len(stack)-1].(*ast.SelectorExpr); ok && sel.Sel == n {
				return
			}
			if kv, ok := stack[len(stack)-1].(*ast.KeyValueExpr); ok && kv.Key == n {
				if v, _ := f.info.Uses[n].(*types.Var); v != nil && v.IsField() {
					return
				}
			}
		}
		if v := f.place(n); v != nil && !f.usedInPlace(n, stack) {
			f.shared[v] = true
		}
	}
}

// usedInPlace reports whether an expression's slice is only used for a moment, so
// that nothing refers to it afterward.
func (f *fieldInfo) usedInPlace(e ast.Expr, stack []ast.Node) bool {
	i := len(stack) - 1
	for ; i >= 0; i-- {
		p, ok := stack[i].(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p
	}
	if i < 0 {
		return false
	}
	switch p := stack[i].(type) {
	case *ast.IndexExpr:
		return p.X == e
	case *ast.SliceExpr:
		return p.X == e // this copies
	case *ast.RangeStmt:
		return p.X == e // see rangedPush
	case *ast.BinaryExpr:
		return true // a comparison with nil
	case *ast.AssignStmt:
		for _, lhs := range p.Lhs {
			if lhs == e {
				return true // checked as a store
			}
		}
	case *ast.UnaryExpr:
		if call, ok := stack[max(i-1, 0)].(*ast.CallExpr); ok && p.Op == token.AND {
			fn := calledFunc(f.info, call)
			return fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == metaPath && fn.Name() == "Push"
		}
	case *ast.CallExpr:
		if f.info.Types[p.Fun].IsType() {
			t := f.info.TypeOf(p)
			return t != nil && isString(t)
		}
		if f.isBuiltin(p, "len", "cap", "copy", "clear") {
			return true
		}
		if f.isBuiltin(p, "append") {
			return p.Args[0] == e || p.Ellipsis.IsValid()
		}
		fn := calledFunc(f.info, p)
		if fn == nil || fn.Pkg() == nil {
			return false
		}
		for i, a := range p.Args {
			if a == e {
				return usesArgOnce[fn.Pkg().Path()+"."+fn.Name()] || f.borrows(fn.Origin(), i)
			}
		}
	}
	return false
}

// usesArgOnce holds functions that do not keep their arguments, or return them.
var usesArgOnce = map[string]bool{
	"strings.Join": true, "slices.Clone": true, "slices.Contains": true, "slices.ContainsFunc": true, "slices.Index": true,
	"slices.IndexFunc": true, "slices.Reverse": true, "slices.Sort": true, "slices.SortFunc": true, "slices.SortStableFunc": true,
	"slices.Equal": true, "slices.Concat": true, "slices.Max": true, "slices.Min": true, "slices.Compact": true, "slices.DeleteFunc": true,
	"slices.EqualFunc": true, "slices.Compare": true, "slices.CompareFunc": true, "slices.CompactFunc": true, "slices.MaxFunc": true,
	"slices.MinFunc": true, "slices.IsSorted": true, "slices.IsSortedFunc": true, "slices.BinarySearch": true, "slices.BinarySearchFunc": true,
	"slices.Repeat": true, "slices.AppendSeq": true,
}

// returnsNew holds functions that return a new slice.
var returnsNew = map[string]bool{
	"slices.Clone": true, "slices.Concat": true, "slices.Collect": true, "slices.Sorted": true, "slices.SortedFunc": true,
	"slices.Compact": true, "slices.DeleteFunc": true, "strings.Split": true, "strings.Fields": true,
	"slices.CompactFunc": true, "slices.Repeat": true, "slices.SortedStableFunc": true, "slices.AppendSeq": true,
	"strings.SplitN": true, "strings.SplitAfter": true, "strings.SplitAfterN": true, "strings.FieldsFunc": true,
}

// borrows reports whether a function of the package only uses parameter i while
// it runs, and calls nothing that could append to what it was given.
func (f *fieldInfo) borrows(fn *types.Func, i int) bool {
	d := f.funcs[fn]
	sig := fn.Signature()
	if d == nil || d.Body == nil || sig.Variadic() || i >= sig.Params().Len() {
		return false
	}
	param := sig.Params().At(i)
	ok := true
	var stack []ast.Node
	ast.Inspect(d.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		switch n := n.(type) {
		case *ast.FuncLit, *ast.SendStmt:
			ok = false
		case *ast.UnaryExpr:
			ok = ok && n.Op != token.ARROW
		case *ast.CallExpr:
			tv := f.info.Types[n.Fun]
			ok = ok && (tv.IsType() || tv.IsBuiltin() || f.info.Types[n].Value != nil)
		case *ast.Ident:
			if f.info.Uses[n] == param {
				ok = ok && f.usedInPlace(n, stack)
			}
		}
		stack = append(stack, n)
		return true
	})
	return ok
}

// litBorrows reports whether a function literal does not keep or return parameter i.
// It can pass it to functions that are known, as those are checked too.
func (f *fieldInfo) litBorrows(lit *ast.FuncLit, i int) bool {
	sig := f.info.TypeOf(lit).(*types.Signature)
	if sig.Variadic() || i >= sig.Params().Len() {
		return false
	}
	ok := true
	var stack []ast.Node
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		if id, isIdent := n.(*ast.Ident); isIdent && f.info.Uses[id] == sig.Params().At(i) && !f.usedInPlace(id, stack) {
			call, isCall := stack[len(stack)-1].(*ast.CallExpr)
			fn := (*types.Func)(nil)
			if isCall {
				fn = calledFunc(f.info, call)
			}
			ok = ok && fn != nil && !holdsSlices(f.info.TypeOf(call)) && (fn.Signature().Recv() == nil || !isInterface(fn.Signature().Recv().Type()))
		}
		stack = append(stack, n)
		return true
	})
	return ok
}

// isFresh reports whether e is a slice that nothing else refers to.
func (f *fieldInfo) isFresh(e ast.Expr) bool {
	e = ast.Unparen(e)
	if f.info.Types[e].IsNil() {
		return true
	}
	switch e := e.(type) {
	case *ast.CompositeLit, *ast.SliceExpr:
		return true
	case *ast.Ident:
		v, _ := f.info.Uses[e].(*types.Var)
		vi := f.vars[v]
		if v == nil || vi == nil || vi.decl.fn == nil || vi.stale || vi.captured || vi.addrTaken {
			return false
		}
		if len(vi.shares) == 0 {
			return len(vi.returns) > 0 // e is being returned
		}
		return len(vi.shares) == 1 && len(vi.returns) == 0 && vi.shares[0].pos == e.Pos() && vi.lastUse(e.Pos())
	case *ast.CallExpr:
		if f.info.Types[e.Fun].IsType() {
			t := f.info.TypeOf(e.Args[0])
			return t != nil && isString(t) || f.isFresh(e.Args[0])
		}
		if f.isBuiltin(e, "make", "append") {
			return true
		}
		fn := calledFunc(f.info, e)
		if fn == nil || fn.Pkg() == nil {
			return false
		}
		return returnsNew[fn.Pkg().Path()+"."+fn.Name()] || f.returnsFresh(fn.Origin())
	}
	return false
}

// returnsFresh reports whether a function of the package always returns a new
// slice, as its only result.
func (f *fieldInfo) returnsFresh(fn *types.Func) bool {
	if fresh, ok := f.fresh[fn]; ok {
		return fresh
	}
	f.fresh[fn] = false // if it calls itself
	d := f.funcs[fn]
	if d == nil || d.Body == nil || fn.Signature().Results().Len() != 1 || fn.Signature().Results().At(0).Name() != "" {
		return false
	}
	fresh := true
	inspectFunc(d.Body, func(n ast.Node) {
		if r, ok := n.(*ast.ReturnStmt); ok {
			fresh = fresh && f.isFresh(r.Results[0])
		}
	})
	f.fresh[fn] = fresh
	return fresh
}

// sameSlice reports whether two expressions are the same variable or field, and
// have no side effects.
func (f *fieldInfo) sameSlice(a, b ast.Expr) bool {
	switch a := ast.Unparen(a).(type) {
	case *ast.Ident:
		b, ok := ast.Unparen(b).(*ast.Ident)
		return ok && f.info.Uses[a] != nil && f.info.Uses[a] == f.info.Uses[b]
	case *ast.SelectorExpr:
		b, ok := ast.Unparen(b).(*ast.SelectorExpr)
		return ok && f.info.Uses[a.Sel] == f.info.Uses[b.Sel] && f.sameSlice(a.X, b.X)
	case *ast.StarExpr:
		b, ok := ast.Unparen(b).(*ast.StarExpr)
		return ok && f.sameSlice(a.X, b.X)
	}
	return false
}

// canPush reports whether appending to e in place can push to its array.
func (f *fieldInfo) canPush(e ast.Expr) bool {
	v := f.place(e)
	return v != nil && !f.shared[v]
}

// fieldOwner describes the struct that holds the field e, or is nil if e is a
// variable.
func (l *lower) fieldOwner(e ast.Expr) *ir.TypeInfo {
	sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
	if !ok || l.info.Selections[sel] == nil {
		return nil
	}
	s := l.info.Selections[sel]
	t := s.Recv()
	for _, i := range s.Index()[:len(s.Index())-1] {
		if p, ok := deref(t); ok {
			t = p
		}
		t = core(t).(*types.Struct).Field(i).Type()
	}
	if p, ok := deref(t); ok {
		t = p
	}
	return l.typeInfo(t)
}

// rangedPush reports whether a loop's body could push to the slice it ranges
// over. Go loops over the slice as it was.
func (l *lower) rangedPush(s *ast.RangeStmt) bool {
	v := l.fields.place(s.X)
	return v != nil && !l.fields.shared[v] && l.fields.appended[v] && l.mayModify(s.Body)
}
