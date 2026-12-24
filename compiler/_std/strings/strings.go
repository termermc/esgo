// Package strings is esgo's version of the standard library package.
package strings

import (
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

//js:inline
func Split(s, sep string) []string { return meta.As[[]string](js.ValueOf(s).Call("split", sep)) }

//js:inline
func Join(elems []string, sep string) string { return js.ValueOf(elems).Call("join", sep).String() }

//js:inline
func Contains(s, substr string) bool { return js.ValueOf(s).Call("includes", substr).Bool() }

//js:inline
func HasPrefix(s, prefix string) bool { return js.ValueOf(s).Call("startsWith", prefix).Bool() }

//js:inline
func HasSuffix(s, suffix string) bool { return js.ValueOf(s).Call("endsWith", suffix).Bool() }

//js:inline
func Index(s, substr string) int { return js.ValueOf(s).Call("indexOf", substr).Int() }

//js:inline
func LastIndex(s, substr string) int { return js.ValueOf(s).Call("lastIndexOf", substr).Int() }

//js:inline
func ToLower(s string) string { return js.ValueOf(s).Call("toLowerCase").String() }

//js:inline
func ToUpper(s string) string { return js.ValueOf(s).Call("toUpperCase").String() }

//js:inline
func TrimSpace(s string) string { return js.ValueOf(s).Call("trim").String() }

//js:inline
func Repeat(s string, count int) string { return js.ValueOf(s).Call("repeat", count).String() }

//js:inline
func ReplaceAll(s, old, new string) string {
	return js.ValueOf(s).Call("split", old).Call("join", new).String()
}

func TrimPrefix(s, prefix string) string {
	if HasPrefix(s, prefix) {
		return s[len(prefix):]
	}
	return s
}

func TrimSuffix(s, suffix string) string {
	if HasSuffix(s, suffix) {
		return s[:len(s)-len(suffix)]
	}
	return s
}

func CutPrefix(s, prefix string) (after string, found bool) {
	if !HasPrefix(s, prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

func CutSuffix(s, suffix string) (before string, found bool) {
	if !HasSuffix(s, suffix) {
		return s, false
	}
	return s[:len(s)-len(suffix)], true
}

func Cut(s, sep string) (before, after string, found bool) {
	if i := Index(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

func EqualFold(s, t string) bool { return ToLower(s) == ToLower(t) }

func Count(s, substr string) int {
	if substr == "" {
		n := 1
		for range s {
			n++
		}
		return n
	}
	return len(meta.As[[]string](js.ValueOf(s).Call("split", substr))) - 1
}

func Fields(s string) []string {
	var out []string
	word := ""
	for _, r := range s {
		if r == ' ' || r >= '\t' && r <= '\r' || r == 0x85 || r == 0xa0 {
			if word != "" {
				out = append(out, word)
				word = ""
			}
			continue
		}
		word += string(r)
	}
	if word != "" {
		out = append(out, word)
	}
	return out
}

// Builder holds its text directly, since JavaScript strings are cheap to extend.
type Builder struct{ s string }

func (b *Builder) WriteString(s string) (int, error) {
	b.s += s
	return len(s), nil
}

func (b *Builder) WriteRune(r rune) (int, error) {
	s := string(r)
	b.s += s
	return len(s), nil
}

// WriteByte adds a character, since strings are not made of bytes here.
func (b *Builder) WriteByte(c byte) error {
	b.s += js.Global().Get("String").Call("fromCharCode", c).String()
	return nil
}

func (b *Builder) Grow(n int) {}

func (b *Builder) String() string { return b.s }

func (b *Builder) Len() int { return len(b.s) }

func (b *Builder) Reset() { b.s = "" }

//js:inline
func IndexByte(s string, c byte) int {
	return js.ValueOf(s).Call("indexOf", js.Global().Get("String").Call("fromCharCode", c)).Int()
}

//js:inline
func LastIndexByte(s string, c byte) int {
	return js.ValueOf(s).Call("lastIndexOf", js.Global().Get("String").Call("fromCharCode", c)).Int()
}

//js:inline
func IndexRune(s string, r rune) int { return Index(s, string(r)) }

//js:inline
func ContainsRune(s string, r rune) bool { return Contains(s, string(r)) }

func IndexAny(s, chars string) int {
	for i, r := range s {
		if ContainsRune(chars, r) {
			return i
		}
	}
	return -1
}

//js:inline
func ContainsAny(s, chars string) bool { return IndexAny(s, chars) >= 0 }

func IndexFunc(s string, f func(rune) bool) int {
	for i, r := range s {
		if f(r) {
			return i
		}
	}
	return -1
}

func Map(mapping func(rune) rune, s string) string {
	out := ""
	for _, r := range s {
		if r = mapping(r); r >= 0 {
			out += string(r)
		}
	}
	return out
}

func TrimLeftFunc(s string, f func(rune) bool) string {
	for i, r := range s {
		if !f(r) {
			return s[i:]
		}
	}
	return ""
}

func TrimRightFunc(s string, f func(rune) bool) string {
	end := 0
	for i, r := range s {
		if !f(r) {
			end = i + len(string(r))
		}
	}
	return s[:end]
}

func TrimFunc(s string, f func(rune) bool) string { return TrimRightFunc(TrimLeftFunc(s, f), f) }

func TrimLeft(s, cutset string) string {
	return TrimLeftFunc(s, func(r rune) bool { return ContainsRune(cutset, r) })
}

func TrimRight(s, cutset string) string {
	return TrimRightFunc(s, func(r rune) bool { return ContainsRune(cutset, r) })
}

func Trim(s, cutset string) string { return TrimRight(TrimLeft(s, cutset), cutset) }
