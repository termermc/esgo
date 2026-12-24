package compiler

import (
	"bytes"
	"go/ast"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"pkg.termer.net/esgo/compiler/internal/ir"
)

const embedPrefix = "//go:embed "

// findEmbeds returns the files that a source file could embed. Lines that only
// look like a comment do no harm, since other code decides what to embed.
func findEmbeds(name string, data []byte) []string {
	if !bytes.Contains(data, []byte(embedPrefix)) {
		return nil
	}
	var out []string
	for line := range strings.Lines(string(data)) {
		if text, ok := strings.CutPrefix(strings.TrimSpace(line), embedPrefix); ok {
			if file := embeddedFile(text); file != "" {
				out = append(out, filepath.Join(filepath.Dir(name), file))
			}
		}
	}
	return out
}

// embeddedFile returns the file in a go:embed comment, or an empty string if it
// has several files or a pattern.
func embeddedFile(text string) string {
	text = strings.TrimSpace(text)
	if s, err := strconv.Unquote(text); err == nil {
		text = s
	} else if strings.ContainsAny(text, " \t\"`") {
		return ""
	}
	if strings.ContainsAny(text, `*?[\`) || strings.HasPrefix(text, "all:") || !filepath.IsLocal(text) {
		return ""
	}
	return filepath.FromSlash(text)
}

// embedHash reads a file that is embedded, and returns its hash.
func (c *Compiler) embedHash(name string) string {
	f, err := c.readFile(name)
	if err != nil {
		delete(c.files, name)
		return ""
	}
	return f.hash
}

func (f *fileState) contentHash() string {
	if f == nil {
		return ""
	}
	return f.hash
}

// embed lowers a variable with a go:embed comment. It reports false if it has none.
func (l *lower) embed(d *ast.GenDecl, spec *ast.ValueSpec, blank bool) bool {
	var comment *ast.Comment
	groups := []*ast.CommentGroup{spec.Doc}
	if !d.Lparen.IsValid() {
		groups = append(groups, d.Doc)
	}
	count := 0
	for _, g := range groups {
		if g == nil {
			continue
		}
		for _, c := range g.List {
			if strings.HasPrefix(c.Text, embedPrefix) {
				comment = c
				count++
			}
		}
	}
	if comment == nil {
		return false
	}
	name := spec.Names[0]
	v, _ := l.info.Defs[name].(*types.Var)
	if v == nil || len(spec.Names) > 1 {
		l.unsupported(spec, "this use of go:embed")
		return true
	}
	bytesType := false
	switch u := v.Type().Underlying().(type) {
	case *types.Slice:
		bytesType = isByte(u.Elem())
	}
	file := embeddedFile(strings.TrimPrefix(comment.Text, embedPrefix))
	if file == "" || count > 1 || !bytesType && !isString(v.Type()) {
		l.unsupported(spec, "go:embed with anything but a single file in a string or []byte")
		return true
	}
	data, ok := l.src.embeds[filepath.Join(filepath.Dir(l.fset.Position(spec.Pos()).Filename), file)]
	if !ok {
		l.errorf(spec, "cannot read %s, which this embeds", file)
		return true
	}
	var x ir.Expr = &ir.StrLit{Value: string(data)}
	switch {
	case !utf8.Valid(data) && !bytesType:
		l.errorf(spec, "%s is not valid UTF-8, so it cannot be a string in JavaScript; use []byte", file)
	case !utf8.Valid(data):
		a := &ir.Array{}
		for _, b := range data {
			a.Elems = append(a.Elems, intLit(int(b)))
		}
		x = a
	case bytesType:
		x = &ir.Call{Fun: &ir.Polyfill{Name: "encodeUTF8"}, Args: []ir.Expr{x}}
	}
	l.pkg.decls = append(l.pkg.decls, &ir.Decl{
		Sym: l.varSym(v), Pos: name.Pos(), NamePos: name.Pos(), Line: l.line(name.Pos()),
		Init: x, Pure: true, BlankBefore: blank, Reassigned: l.reassigned(v),
	})
	return true
}
