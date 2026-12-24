//go:build !js

package kwy

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"pkg.termer.net/kwy/css"
)

// style makes the page load a sheet, unless its name is empty.
func (r *renderer) style(sheet string) {
	if sheet != "" && sheet != css.GlobalName && !slices.Contains(r.styles, sheet) {
		r.styles = append(r.styles, sheet)
	}
}

// stylesOf adds the sheets that code for the browser can use. The HTML may not have all
// of their classes yet. During development, that code loads them itself.
func (r *renderer) stylesOf(f assetFile) {
	for _, pkg := range f.Styles {
		for _, name := range css.Packages()[pkg] {
			r.style(name)
		}
	}
}

// styleURLs returns the URLs of the global sheet, and those that r needs.
func (r *renderer) styleURLs() []string {
	var out []string
	for _, f := range css.Files() {
		if f.Sheet == css.GlobalName || slices.Contains(r.styles, f.Sheet) {
			out = append(out, r.assets.styleURL(f))
		}
	}
	return out
}

func (a *Assets) styleURL(f css.File) string {
	if a.styles != "" {
		return a.path + a.styles + f.Sheet + "-dev.css"
	}
	return a.path + f.Name()
}

// checkStyles reports packages whose code is in the browser, but not in this program,
// which then does not have their styles.
func (r *renderer) checkStyles() {
	known := css.Packages()
	if _, ok := known[""]; ok {
		return // an interpreter runs the app
	}
	for _, pkg := range r.assets.styled {
		if _, ok := known[pkg]; !ok {
			r.problem(fmt.Errorf("the styles of package %s are missing, because the program that creates this page does not import it", pkg))
		}
	}
}

// laterStyles returns JSON with the URLs of the sheets for each package that has some,
// apart from the global one. See PackageID.
func (a *Assets) laterStyles() string {
	urls := map[string]string{}
	for _, f := range css.Files() {
		urls[f.Sheet] = a.styleURL(f)
	}
	out := map[string][]string{}
	for pkg, sheets := range css.Packages() {
		id := ""
		if pkg != "" {
			id = PackageID(pkg)
		}
		for _, name := range sheets {
			out[id] = append(out[id], urls[name])
		}
	}
	if len(out) == 0 {
		return ""
	}
	data, err := json.Marshal(out)
	if err != nil {
		panic(err) // not possible for strings
	}
	return string(data)
}

// PackageID returns what identifies a package of the app in files for the browser. Only
// package build uses it.
func PackageID(path string) string {
	h := fnv.New32a()
	h.Write([]byte(path))
	return strconv.FormatUint(uint64(h.Sum32()), 36)
}

// serveStyles serves a sheet, if name is that of its file.
func (a *Assets) serveStyles(w http.ResponseWriter, name string) bool {
	if a.styles != "" || !strings.HasSuffix(name, ".css") {
		return false
	}
	for _, f := range css.Files() {
		if f.Name() == name {
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			io.WriteString(w, f.Text)
			return true
		}
	}
	return false
}
