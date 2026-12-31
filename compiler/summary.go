package compiler

import (
	"cmp"
	"fmt"
	"go/types"
	"maps"
	"reflect"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

// A package's summary is everything about it that can affect how the packages
// that import it are compiled. It has two parts: its API, which is known after
// type checking, and facts about its functions, which are known after lowering.

// api returns a hash of the package's API, and the other packages whose types are
// part of it. This includes unexported types that exported ones contain, since
// copying a struct depends on all of its fields.
func (s *source) api() (string, []string) {
	var b strings.Builder
	fmt.Fprintln(&b, s.name, s.external)
	mentions := map[string]bool{}
	seen := map[*types.TypeName]bool{}
	var queue []*types.TypeName
	visited := map[types.Type]bool{}
	var visit func(t types.Type)
	visit = func(t types.Type) {
		if t == nil || visited[t] {
			return
		}
		visited[t] = true
		named := func(obj *types.TypeName, args *types.TypeList) {
			for arg := range args.Types() {
				visit(arg)
			}
			switch {
			case obj.Pkg() == nil:
			case obj.Pkg() != s.types:
				mentions[obj.Pkg().Path()] = true
			case !seen[obj]:
				seen[obj] = true
				queue = append(queue, obj)
			}
		}
		switch t := t.(type) {
		case *types.Alias:
			named(t.Obj(), t.TypeArgs())
			visit(types.Unalias(t))
		case *types.Named:
			named(t.Obj(), t.TypeArgs())
		case *types.TypeParam:
			visit(t.Constraint())
		case *types.Pointer:
			visit(t.Elem())
		case *types.Slice:
			visit(t.Elem())
		case *types.Array:
			visit(t.Elem())
		case *types.Chan:
			visit(t.Elem())
		case *types.Map:
			visit(t.Key())
			visit(t.Elem())
		case *types.Tuple:
			for v := range t.Variables() {
				visit(v.Type())
			}
		case *types.Signature:
			for tp := range t.TypeParams().TypeParams() {
				visit(tp)
			}
			visit(t.Params())
			visit(t.Results())
		case *types.Struct:
			for f := range t.Fields() {
				visit(f.Type())
			}
		case *types.Union:
			for term := range t.Terms() {
				visit(term.Type())
			}
		case *types.Interface:
			for e := range t.EmbeddedTypes() {
				visit(e)
			}
			for m := range t.ExplicitMethods() {
				visit(m.Type())
				if set := s.methods[m]; set != nil {
					fmt.Fprintln(&b, "method", m.Name(), slices.Sorted(maps.Keys(set)))
				}
			}
		}
	}
	typeParams := func(list *types.TypeParamList) {
		for tp := range list.TypeParams() {
			fmt.Fprintln(&b, "  param", tp, types.TypeString(tp.Constraint(), nil))
			visit(tp)
		}
	}
	scope := s.types.Scope()
	for _, name := range scope.Names() {
		obj := scope.Lookup(name)
		if !obj.Exported() {
			continue
		}
		if t, ok := obj.(*types.TypeName); ok {
			if !seen[t] {
				seen[t] = true
				queue = append(queue, t)
			}
			continue
		}
		fmt.Fprintln(&b, obj)
		if c, ok := obj.(*types.Const); ok {
			fmt.Fprintln(&b, "  =", c.Val().ExactString())
		}
		if fn, ok := obj.(*types.Func); ok {
			typeParams(fn.Signature().TypeParams())
		}
		visit(obj.Type())
	}
	for len(queue) > 0 {
		obj := queue[0]
		queue = queue[1:]
		fmt.Fprintln(&b, obj, s.locals[obj])
		var u types.Type
		switch t := obj.Type().(type) {
		case *types.Alias:
			typeParams(t.TypeParams())
			u = t.Rhs()
		case *types.Named:
			typeParams(t.TypeParams())
			u = t.Underlying()
			methods := slices.Collect(t.Methods())
			slices.SortFunc(methods, func(a, b *types.Func) int { return cmp.Compare(a.Name(), b.Name()) })
			for _, m := range methods {
				fmt.Fprintln(&b, "  ", m)
				visit(m.Type())
			}
		default:
			u = t
		}
		fmt.Fprintln(&b, "  ", types.TypeString(u, nil))
		visit(u)
	}
	for _, k := range slices.Sorted(maps.Keys(s.directives)) {
		fmt.Fprintln(&b, k, slices.Sorted(maps.Keys(s.directives[k])))
	}
	return hash(b.String()), slices.Sorted(maps.Keys(mentions))
}

// factsSummary returns a hash of the facts that importers of a package can use:
// those of its exported functions, and of all methods.
func (p *program) factsSummary(s *source) string {
	var b strings.Builder
	var fns []*types.Func
	for _, obj := range s.info.Defs {
		if fn, ok := obj.(*types.Func); ok && (fn.Exported() || fn.Signature().Recv() != nil) {
			if recv := fn.Signature().Recv(); recv != nil && isInterface(recv.Type()) {
				continue // has no code
			}
			fns = append(fns, fn)
		}
	}
	slices.SortFunc(fns, func(a, b *types.Func) int { return cmp.Compare(a.Pos(), b.Pos()) })
	var lines []string
	for _, fn := range fns {
		key := funcKey(fn)
		f := p.facts[key]
		if f == nil {
			continue
		}
		b.Reset()
		fmt.Fprintln(&b, key, f.Async, f.CallsRecover, f.ToJSON != nil)
		fmt.Fprintln(&b, sortedHidden(f.Hidden))
		for _, m := range []map[int]bool{f.WritesParam, f.Stores, f.Compares, f.Boxes, f.Keeps, f.Tasks, f.Effects.params} {
			fmt.Fprintln(&b, slices.Sorted(maps.Keys(m)))
		}
		fmt.Fprintln(&b, slices.Sorted(maps.Keys(f.WritesTo)), f.Effects.any)
		for _, r := range f.Parts {
			fmt.Fprintln(&b, r.at, r.of, r.same)
		}
		var places []string
		for _, pl := range f.Effects.places {
			places = append(places, pl.key)
		}
		slices.Sort(places)
		fmt.Fprintln(&b, places)
		if in := f.Inline; in != nil {
			d := &dumper{b: &b, locals: map[*ir.Local]int{}}
			for _, l := range in.params {
				d.value(reflect.ValueOf(l))
			}
			fmt.Fprint(&b, in.rest)
			d.node(in.stmt)
			d.node(in.result)
		}
		lines = append(lines, b.String())
	}
	// Moving a function within its package does not matter.
	slices.Sort(lines)
	lines = append(lines, fmt.Sprint(s.dynamicOnly))
	lines = append(lines, strings.Join(slices.Sorted(maps.Keys(p.addrTypes[s.path])), "\n"))
	return hash(strings.Join(lines, "\n"))
}

// dumper writes IR as text that is the same whenever its meaning is.
type dumper struct {
	b      *strings.Builder
	locals map[*ir.Local]int
}

func (d *dumper) node(n any) {
	if n == nil {
		d.b.WriteString(" nil")
		return
	}
	d.value(reflect.ValueOf(n))
}

func (d *dumper) value(v reflect.Value) {
	if !v.IsValid() {
		d.b.WriteString(" nil")
		return
	}
	if (v.Kind() == reflect.Interface || v.Kind() == reflect.Pointer) && v.IsNil() {
		d.b.WriteString(" nil")
		return
	}
	if v.CanInterface() {
		switch x := v.Interface().(type) {
		case *ir.Local:
			if _, ok := d.locals[x]; !ok {
				d.locals[x] = len(d.locals)
			}
			fmt.Fprintf(d.b, " %%%d:%s:%t:%t", d.locals[x], x.Name, x.Boxed, x.Reassigned)
			return
		case *ir.Sym:
			fmt.Fprintf(d.b, " %s.%s:%d", x.Pkg, x.Name, x.Kind)
			return
		case *ir.TypeInfo:
			fmt.Fprintf(d.b, " type(%s)", x.Shape)
			return
		case types.Type:
			fmt.Fprintf(d.b, " type(%s)", types.TypeString(x, nil))
			return
		}
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		d.value(v.Elem())
	case reflect.Struct:
		fmt.Fprintf(d.b, " %s{", v.Type().Name())
		for i := range v.NumField() {
			d.value(v.Field(i))
		}
		d.b.WriteString("}")
	case reflect.Slice:
		d.b.WriteString(" [")
		for i := range v.Len() {
			d.value(v.Index(i))
		}
		d.b.WriteString("]")
	default:
		fmt.Fprintf(d.b, " %#v", v)
	}
}
