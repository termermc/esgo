package ir

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// reflected calls f for each node directly inside a struct value.
func reflected(v reflect.Value, f func(reflect.Value)) {
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}
	for i := range v.NumField() {
		field := v.Field(i)
		switch field.Kind() {
		case reflect.Interface:
			if !field.IsNil() && IsNode(field.Interface()) {
				f(field.Elem())
			}
		case reflect.Slice:
			for j := range field.Len() {
				e := field.Index(j)
				if e.Kind() == reflect.Interface && !e.IsNil() {
					f(e.Elem())
				} else if e.Kind() == reflect.Struct || e.Type() == reflect.TypeFor[*Case]() {
					reflected(e, f)
				}
			}
		}
	}
}

// fill returns a value whose fields all hold nodes, which it adds to want.
func fill(v reflect.Value) {
	for i := range v.NumField() {
		field := v.Field(i)
		if !field.CanSet() {
			continue
		}
		set := func(v reflect.Value) {
			switch v.Type() {
			case reflect.TypeFor[Expr](), reflect.TypeFor[any]():
				v.Set(reflect.ValueOf(&Lit{}))
			case reflect.TypeFor[Stmt]():
				v.Set(reflect.ValueOf(&Branch{}))
			case reflect.TypeFor[*Case]():
				c := &Case{}
				fill(reflect.ValueOf(c).Elem())
				v.Set(reflect.ValueOf(c))
			default:
				if v.Kind() == reflect.Struct {
					fill(v)
				}
			}
		}
		if field.Kind() == reflect.Slice {
			field.Set(reflect.MakeSlice(field.Type(), 2, 2))
			set(field.Index(0))
			set(field.Index(1))
		} else if field.Kind() == reflect.Interface {
			set(field)
		}
	}
}

// TestWalk checks that Walk visits every field of every node.
func TestWalk(t *testing.T) {
	known := []any{
		&Append{}, &Array{}, &Assign{}, &AssignTuple{}, &Await{}, &Binary{}, &Bits64{}, &Blank{}, &Block{},
		&Bounded{}, &Box{}, &Branch{}, &Call{}, &Codec{}, &Cond{}, &Construct{}, &Copy{}, &Decl{}, &Declare{},
		&DeferScope{}, &Deref{}, &Destructure{}, &Dyn{}, &Equal{}, &ExprStmt{}, &FieldPtr{}, &Fits32{}, &For{},
		&ForOf{}, &Forwarder{}, &Func{}, &Global{}, &If{}, &IfaceCall{}, &IncDec{}, &Index{}, &IntDiv{}, &IntRem{},
		&JSArg{}, &JSON{}, &Labeled{}, &Layout{}, &Lit{}, &Local{}, &LocalRef{}, &Member{}, &Method{}, &NewExpr{}, &Null{},
		&Object{}, &OmitZero{}, &Panic{}, &Polyfill{}, &Prop{}, &Replace{}, &Return{}, &SetPtr{}, &Shift{}, &Spread{},
		&StoredByte{}, &StrLit{}, &Switch{}, &Sym{}, &SymRef{}, &ToIface{}, &ToPtr{}, &TryFinally{}, &TypeAssert{},
		&TypeInfo{}, &TypeTest{}, &Unary{}, &Undefined{},
	}
	// The list above must be complete.
	for _, name := range []string{"ir.go", "types.go"} {
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if spec, ok := n.(*ast.TypeSpec); ok {
				_, isStruct := spec.Type.(*ast.StructType)
				name := spec.Name.Name
				if isStruct && ast.IsExported(name) && name != "Case" && !slices.ContainsFunc(known, func(n any) bool { return reflect.TypeOf(n).Elem().Name() == name }) {
					t.Errorf("add %s to this test", name)
				}
			}
			return true
		})
	}
	for _, n := range known {
		fill(reflect.ValueOf(n).Elem())
		var want, got []any
		reflected(reflect.ValueOf(n), func(v reflect.Value) { want = append(want, v.Interface()) })
		children(n, func(n any) bool {
			got = append(got, n)
			return false
		})
		if !slices.Equal(got, want) {
			t.Errorf("%s: visits %d nodes, want %d", strings.TrimPrefix(reflect.TypeOf(n).String(), "*ir."), len(got), len(want))
		}
	}
}
