// Package hot updates running programs when their source code changes, without
// losing their state.
//
// It has three layers, and each can be used without those after it: Output and
// Plan describe how to update a program, client.js applies that in a browser, and
// Server connects the two.
package hot

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"pkg.termer.net/esgo/compiler"
)

// Output prepares a module for updates. It must be the Output of the compiler
// configuration, or be called by it.
//
// The module gets a function that evaluates code in its scope. It is registered
// under the module's URL, since importing a program's main module again could run
// it twice.
func Output(f *compiler.File) error {
	if f.Package == "" || f.Code == "" {
		return nil
	}
	// This goes on the last line of the first declaration. The rest of the module
	// must not run first, since main might never return, and no line may move,
	// since the source map is already there.
	first := f.Decls[0].Code
	i := strings.Index(f.Code, first)
	if i < 0 {
		return fmt.Errorf("hot: the first declaration is not in the code")
	}
	i += len(first)
	f.Code = f.Code[:i] + "; (globalThis.$hotModules ??= new Map()).set(import.meta.url, ($code, $v) => eval($code));" + f.Code[i:]
	return nil
}

// Update describes how to change a running program.
type Update struct {
	// Reload lists reasons why it cannot be changed. If there are any, the page has
	// to load the new version.
	Reload []string `json:"reload,omitempty"`
	// Modules lists the modules to change.
	Modules []Module `json:"modules,omitempty"`
}

// Module describes how to change a module.
type Module struct {
	Path string `json:"path"`
	// Imports lists the paths of modules that Scope uses.
	Imports []string `json:"imports,omitempty"`
	// Scope is code that declares names that the module did not have when it was
	// loaded.
	Scope string `json:"scope,omitempty"`
	Parts []Part `json:"parts"`
}

// Part is a new version of a declaration.
type Part struct {
	Name string `json:"name"`
	// Added is set if the loaded module does not have the name.
	Added bool `json:"added,omitempty"`
	// Kind is compiler.FuncDecl, TypeDecl for a class, or ConstDecl. Only the
	// methods of an existing class are replaced.
	Kind compiler.Kind `json:"kind"`
	Code string        `json:"code"`
	Map  string        `json:"map,omitempty"` // a data URL of the source map
}

// NeedsReload returns why a change cannot be applied to a running program, or an
// empty string if it can.
//
// Functions can always be replaced, unless they only run when the program starts.
// Types and variables cannot, because existing values would not match.
func NeedsReload(c compiler.Change) string {
	d := c.New
	if d == nil {
		d = c.Old
	}
	name := d.Name
	if name == "" {
		name = d.JS
	}
	if c.Package == "" {
		return "polyfill " + name + " changed"
	}
	switch d.Kind {
	case compiler.FuncDecl:
		if d.Name == "main" {
			return "func main changed" // it already ran
		}
		return ""
	case compiler.ImportDecl:
		return ""
	case compiler.ConstDecl:
		if c.Old == nil || c.New == nil {
			return ""
		}
	case compiler.TypeDecl:
		if c.Old == nil || c.New == nil || c.Old.Type == c.New.Type && c.Old.JS == c.New.JS {
			return ""
		}
	case compiler.VarDecl:
		if c.New == nil {
			return "" // nothing uses it
		}
	case compiler.InitDecl:
		return "code that runs at the start changed"
	case compiler.ExportList:
		return "exports changed"
	}
	return fmt.Sprintf("%s %s changed", d.Kind, name)
}

// Plan returns how to turn a program into its next version. The program loaded one
// version, and was updated to another one since, which is applied. Those are the
// same if there were no updates. All must come from the same configuration.
//
// needsReload decides which changes can be applied, and is usually NeedsReload.
func Plan(loaded, applied, next *compiler.Result, needsReload func(compiler.Change) string) Update {
	var u Update
	changes := compiler.Diff(applied, next)
	for _, c := range changes {
		if why := needsReload(c); why != "" && !slices.Contains(u.Reload, why) {
			u.Reload = append(u.Reload, why)
		}
	}
	before, after := byPath(loaded), byPath(next)
	current := byPath(applied)

	// Modules that are not the same as when they were loaded.
	added := map[string]map[string]*compiler.Decl{} // by path and name
	for path, f := range after {
		old := before[path]
		if old == nil {
			continue
		}
		had := names(old)
		for i := range f.Decls {
			d := &f.Decls[i]
			if d.JS != "" && d.Code != "" && d.Kind != compiler.ImportDecl && d.Kind != compiler.VarDecl && (had[d.JS] == nil || had[d.JS].Kind != d.Kind) {
				if added[path] == nil {
					added[path] = map[string]*compiler.Decl{}
				}
				added[path][d.JS] = d
			}
		}
	}

	var m *Module
	for _, c := range changes {
		d := c.New
		if d == nil || d.JS == "" || d.Code == "" || d.Kind == compiler.VarDecl {
			continue
		}
		if d.Kind == compiler.ImportDecl {
			// Functions that did not change could use the same name for something
			// else now.
			if was := names(current[c.Path])[d.JS]; c.Package != "" && was != nil && was.Name != d.Name {
				u.Reload = append(u.Reload, "import "+d.JS+" changed")
			}
			if d.Name != "" && before[pathOf(next, d.Name)] == nil {
				u.Reload = append(u.Reload, "package "+d.Name+" is new")
			}
			continue
		}
		if before[c.Path] == nil {
			continue // nothing that is loaded uses it, or there is a new import
		}
		if m == nil || m.Path != c.Path {
			u.Modules = append(u.Modules, Module{Path: c.Path})
			m = &u.Modules[len(u.Modules)-1]
			m.addScope(before, after[c.Path], next, added)
		}
		p := Part{Name: d.JS, Added: added[c.Path][d.JS] != nil, Kind: d.Kind, Code: d.Code}
		if text := d.SourceMap(); text != "" {
			p.Map = "data:application/json;base64," + base64.StdEncoding.EncodeToString([]byte(text))
		}
		m.Parts = append(m.Parts, p)
	}
	if len(u.Reload) > 0 {
		u.Modules = nil
	}
	return u
}

// addScope finds the names in f that the loaded module does not have.
func (m *Module) addScope(before map[string]*compiler.File, f *compiler.File, next *compiler.Result, added map[string]map[string]*compiler.Decl) {
	var b strings.Builder
	had := names(before[f.Path])
	for i := range f.Decls {
		d := &f.Decls[i]
		switch {
		case d.Kind == compiler.ImportDecl && d.Name == "":
			// Polyfills, which only have to be complete.
			missing := slices.DeleteFunc(strings.Split(d.JS, ","), func(name string) bool { return had[name] != nil })
			if len(missing) > 0 {
				path := polyfills(next)
				fmt.Fprintf(&b, "const { %s } = $v.module(%s);\n", strings.Join(missing, ", "), quote(path))
				m.Imports = append(m.Imports, path)
			}
		case d.Kind == compiler.ImportDecl:
			path := pathOf(next, d.Name)
			if path != "" && (had[d.JS] == nil || had[d.JS].Name != d.Name || len(added[path]) > 0) {
				fmt.Fprintf(&b, "const %s = $v.module(%s);\n", d.JS, quote(path))
				m.Imports = append(m.Imports, path)
			}
		case added[f.Path][d.JS] == nil:
		case d.Kind == compiler.ConstDecl:
			b.WriteString(d.Code + ";\n")
		case d.Kind == compiler.TypeDecl:
			// There must only be one, or instanceof would not work.
			fmt.Fprintf(&b, "const %s = $v.define(%s, () => %s);\n", d.JS, quote(d.JS), d.Code)
		default:
			fmt.Fprintf(&b, "const %s = $v.added(%s);\n", d.JS, quote(d.JS))
		}
	}
	m.Scope = b.String()
}

// names returns the declarations of a module by each name that they declare.
func names(f *compiler.File) map[string]*compiler.Decl {
	out := map[string]*compiler.Decl{}
	if f == nil {
		return out
	}
	for i := range f.Decls {
		if d := &f.Decls[i]; d.JS != "" {
			for name := range strings.SplitSeq(d.JS, ",") {
				out[name] = d
			}
		}
	}
	return out
}

func byPath(r *compiler.Result) map[string]*compiler.File {
	out := map[string]*compiler.File{}
	for i := range r.Files {
		out[r.Files[i].Path] = &r.Files[i]
	}
	return out
}

// pathOf returns the path of a package's module, or an empty string if it is not
// part of the result.
func pathOf(r *compiler.Result, pkg string) string {
	for _, f := range r.Files {
		if f.Package == pkg {
			return f.Path
		}
	}
	return ""
}

func polyfills(r *compiler.Result) string { return pathOf(r, "") }

func quote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err) // not possible for a string
	}
	return string(b)
}
