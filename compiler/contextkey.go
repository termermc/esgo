package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/constant"
	"go/types"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// contextKeyParam returns which parameter of a function is the key of a context's value, or
// -1. The standard library itself passes on keys that are already converted.
func (l *lower) contextKeyParam(fn *types.Func) int {
	if fn.Pkg() == nil || fn.Pkg().Path() != "context" || l.src.path == "context" {
		return -1
	}
	switch recv := fn.Signature().Recv(); {
	case recv == nil && fn.Name() == "WithValue":
		return 1
	case recv != nil && fn.Name() == "Value":
		return 0
	}
	return -1
}

// contextKey changes the key in the arguments of a call to WithValue or Value, so that keys are
// the same in JavaScript if they are in Go. Most keys are values of a type that exists only for
// them, such as an empty struct or an integer. An interface in JavaScript does not have that type,
// so the key becomes a string with a hash of it, and its value.
func (l *lower) contextKey(call *ast.CallExpr, fn *types.Func, args []ir.Expr) {
	i := l.contextKeyParam(fn)
	if i < 0 {
		return
	}
	if i >= len(call.Args) || len(args) != len(call.Args) {
		l.unsupported(call, "passing several results to "+displayName(l.src, fn))
		return
	}
	arg := call.Args[i]
	tv := l.info.Types[arg]
	t := types.Unalias(tv.Type)
	if tv.IsNil() {
		l.errorf(arg, "the key of a context cannot be nil")
		return
	}
	if isInterface(t) || typeParam(t) != nil {
		l.errorf(arg, "the key of a context cannot be of type %s, because esgo must know the type of the key", l.typeName(tv.Type))
		return
	}
	var value ir.Expr
	switch u := t.Underlying().(type) {
	case *types.Pointer, *types.Chan:
		return // compared by identity, as in Go
	case *types.Struct:
		if u.NumFields() > 0 {
			l.errorf(arg, "the key of a context cannot be a struct with fields; use an empty struct or a pointer")
			return
		}
		if !isPure(args[i]) {
			l.unsupported(arg, "calling a function for the key of a context")
			return
		}
	case *types.Basic:
		if u.Info()&(types.IsInteger|types.IsString|types.IsBoolean) == 0 {
			l.errorf(arg, "the key of a context cannot be of type %s", l.typeName(tv.Type))
			return
		}
		value = l.expr(arg)
	default:
		l.errorf(arg, "the key of a context cannot be of type %s", l.typeName(tv.Type))
		return
	}
	id, ok := l.typeID(t)
	if !ok {
		l.errorf(arg, "the key of a context cannot be of type %s, because its type arguments are not known here", l.typeName(tv.Type))
		return
	}
	sum := sha256.Sum256([]byte(id))
	text := hex.EncodeToString(sum[:6])
	switch {
	case value == nil:
		args[i] = &ir.StrLit{Value: text}
	case tv.Value == nil:
		args[i] = &ir.Binary{Op: "+", X: &ir.StrLit{Value: text + ":"}, Y: value}
	case tv.Value.Kind() == constant.String:
		args[i] = &ir.StrLit{Value: text + ":" + constant.StringVal(tv.Value)}
	default:
		args[i] = &ir.StrLit{Value: text + ":" + tv.Value.ExactString()}
	}
}

// checkContext reports types with their own version of a context's methods where they become a
// context. Those that only embed one are fine. For others, package context would need code
// with channels in every program, to notice when they are done.
func (l *lower) checkContext(n ast.Node, from, to types.Type) {
	if l.src.path == "context" {
		return
	}
	methods := []string{"Deadline", "Done", "Err", "Value"}
	set := to.Underlying().(*types.Interface)
	for _, name := range methods {
		if m, _, _ := types.LookupFieldOrMethod(set, false, nil, name); m == nil {
			return
		}
	}
	for _, name := range methods {
		if m, _, _ := types.LookupFieldOrMethod(from, true, nil, name); m != nil && m.Pkg() != nil && m.Pkg().Path() != "context" {
			l.errorf(n, "%s cannot be a context, because it has its own method %s; embed a context without changing its methods", l.typeName(from), name)
			return
		}
	}
}

// typeID returns text that is the same only for identical types. It returns false for types
// that depend on a type parameter, and for some that are not useful as the type arguments of a
// key.
func (l *lower) typeID(t types.Type) (string, bool) {
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		return t.Name(), true
	case *types.Pointer:
		id, ok := l.typeID(t.Elem())
		return "*" + id, ok
	case *types.Slice:
		id, ok := l.typeID(t.Elem())
		return "[]" + id, ok
	case *types.Struct:
		return "struct{}", t.NumFields() == 0
	case *types.Named:
		obj := t.Obj()
		id := obj.Name()
		if obj.Pkg() != nil {
			id = obj.Pkg().Path() + "." + id
			if obj.Parent() != obj.Pkg().Scope() {
				id += "$" + itoa(l.sources[obj.Pkg().Path()].locals[t.Origin().Obj()]) // declared in a function
			}
		}
		var args []string
		for a := range t.TypeArgs().Types() {
			arg, ok := l.typeID(a)
			if !ok {
				return "", false
			}
			args = append(args, arg)
		}
		if args != nil {
			id += "[" + strings.Join(args, ",") + "]"
		}
		return id, true
	}
	return "", false
}
