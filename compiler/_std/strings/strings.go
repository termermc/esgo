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

func (b *Builder) String() string { return b.s }

func (b *Builder) Len() int { return len(b.s) }

func (b *Builder) Reset() { b.s = "" }
