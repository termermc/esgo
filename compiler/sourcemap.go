package compiler

import (
	"encoding/json"
	"go/ast"
	"go/token"
	"path"
	"path/filepath"
	"strings"

	"pkg.termer.net/esgo/compiler/internal/js"
)

// origin is where an IR node comes from.
type origin struct {
	pos token.Pos
	fun token.Pos // for calls, the name of the function
}

func (p *Program) newOrigins() map[any]origin {
	if !p.cfg.SourceMaps {
		return nil
	}
	return map[any]origin{}
}

// from records that x comes from n, unless something more specific is known.
//
// The bodies of inlined functions come from the call instead. That is less
// precise, but a package's output must not depend on positions in others, or it
// would have to be generated again whenever those move.
func (l *lower) from(x any, n ast.Node) {
	origins := l.pkg.originsOrNil()
	if origins == nil || x == nil {
		return
	}
	switch y := x.(type) {
	case *Null, *Undefined, *Blank:
		return // these have no address of their own
	case *Await:
		l.from(y.X, n)
	}
	if _, ok := origins[x]; ok {
		return
	}
	o := origin{pos: n.Pos()}
	if e, ok := n.(ast.Expr); ok {
		if call, ok := ast.Unparen(e).(*ast.CallExpr); ok {
			o.fun = calledName(call.Fun)
		}
	}
	origins[x] = o
}

func (p *loweredPkg) originsOrNil() map[any]origin {
	if p == nil {
		return nil
	}
	return p.origins
}

// calledName returns the position that stack traces should have for a call.
func calledName(fun ast.Expr) token.Pos {
	switch fun := ast.Unparen(fun).(type) {
	case *ast.SelectorExpr:
		return fun.Sel.Pos()
	case *ast.IndexExpr:
		return calledName(fun.X)
	case *ast.IndexListExpr:
		return calledName(fun.X)
	}
	return fun.Pos()
}

func (g *gen) origin(x any) (origin, bool) {
	if g.pkg.origins == nil || x == nil {
		return origin{}, false
	}
	o, ok := g.pkg.origins[x]
	return o, ok
}

// sourceMap returns a version 3 source map. Sources are named after their
// packages, so that they do not depend on where anything is on this computer,
// and the map contains their text.
func (g *gen) sourceMap(marks []js.Mark) string {
	out := struct {
		Version  int      `json:"version"`
		File     string   `json:"file"`
		Sources  []string `json:"sources"`
		Content  []string `json:"sourcesContent"`
		Names    []string `json:"names"`
		Mappings string   `json:"mappings"`
	}{Version: 3, File: path.Base(g.path), Sources: []string{}, Content: []string{}, Names: []string{}}

	files := make([]*token.File, len(g.pkg.files))
	for i, f := range g.pkg.files {
		files[i] = g.fset.File(f.FileStart)
	}
	sources, names := map[int]int{}, map[string]int{}
	var b strings.Builder
	// These are relative to the previous segment, except for columns in the
	// output, which start again on each line.
	var line, col, source, srcLine, srcCol, name int
	var last, prev js.Mark
	for i, m := range marks {
		if i > 0 && m.Line == prev.Line && m.At == last.At && m.Name == "" && last.Name == "" {
			continue // the same as what is before it
		}
		file := fileAt(files, token.Pos(m.At))
		if file < 0 && (i == 0 || last.At == 0) {
			prev, last = m, js.Mark{}
			continue
		}
		if m.Line > line {
			b.WriteString(strings.Repeat(";", m.Line-line))
			line, col = m.Line, 0
		} else if b.Len() > 0 && b.String()[b.Len()-1] != ';' {
			b.WriteByte(',')
		}
		vlq(&b, m.Col-col)
		col = m.Col
		prev, last = m, m
		if file < 0 {
			last.At = 0
			continue
		}
		index, ok := sources[file]
		if !ok {
			index = len(sources)
			sources[file] = index
			out.Sources = append(out.Sources, "esgo:///"+g.pkg.path+"/"+filepath.Base(files[file].Name()))
			out.Content = append(out.Content, string(g.pkg.texts[file]))
		}
		l, c := position(files[file], g.pkg.texts[file], token.Pos(m.At))
		vlq(&b, index-source)
		vlq(&b, l-srcLine)
		vlq(&b, c-srcCol)
		source, srcLine, srcCol = index, l, c
		if m.Name != "" {
			index, ok := names[m.Name]
			if !ok {
				index = len(names)
				names[m.Name] = index
				out.Names = append(out.Names, m.Name)
			}
			vlq(&b, index-name)
			name = index
		}
	}
	out.Mappings = b.String()
	var text strings.Builder
	enc := json.NewEncoder(&text)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(out); err != nil {
		panic(err) // it only holds strings
	}
	return text.String()
}

func fileAt(files []*token.File, pos token.Pos) int {
	for i, f := range files {
		if f != nil && pos.IsValid() && f.Base() <= int(pos) && int(pos) <= f.Base()+f.Size() {
			return i
		}
	}
	return -1
}

// position returns a line and column from 0, with columns in UTF-16 units.
func position(f *token.File, text []byte, pos token.Pos) (line, col int) {
	p := f.PositionFor(pos, false) // ignore //line comments, which the text does not
	return p.Line - 1, js.Width(string(text[p.Offset-p.Column+1 : p.Offset]))
}

const base64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"

// vlq writes a number in the format that source maps use.
func vlq(b *strings.Builder, n int) {
	u := uint(n) << 1
	if n < 0 {
		u = uint(-n)<<1 | 1
	}
	for {
		digit := u & 31
		if u >>= 5; u != 0 {
			digit |= 32
		}
		b.WriteByte(base64[digit])
		if u == 0 {
			return
		}
	}
}
