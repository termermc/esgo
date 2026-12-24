// Package strings is esgo's version of the standard library package.
package strings

import (
	"cmp"
	"iter"
	"slices"
	"syscall/js"

	"pkg.termer.net/esgo/meta"
)

// The compiler writes simple calls of Split, Replace, and ReplaceAll as JavaScript.

func Split(s, sep string) []string {
	if sep == "" {
		return meta.As[[]string](js.Global().Get("Array").Call("from", s)) // not in half characters
	}
	return meta.As[[]string](js.ValueOf(s).Call("split", sep))
}

// limit joins the last parts, so that at most n are left if n is positive.
func limit(parts []string, n int, sep string) []string {
	if n <= 0 || n >= len(parts) {
		return parts
	}
	return append(parts[:n-1], Join(parts[n-1:], sep))
}

func SplitN(s, sep string, n int) []string {
	if n == 0 {
		return nil
	}
	return limit(Split(s, sep), n, sep)
}

func SplitAfterN(s, sep string, n int) []string {
	parts := SplitN(s, sep, n)
	for i := range len(parts) - 1 {
		parts[i] += sep
	}
	return parts
}

func SplitAfter(s, sep string) []string { return SplitAfterN(s, sep, -1) }

func lines(s string) []string {
	m := js.ValueOf(s).Call("match", js.Global().Get("RegExp").New(`[^\n]*\n|[^\n]+`, "g"))
	if m.IsNull() {
		return nil
	}
	return meta.As[[]string](m)
}

// Loops use the function that returns a slice instead of these. See nativeRange.

func SplitSeq(s, sep string) iter.Seq[string] { return slices.Values(Split(s, sep)) }

func SplitAfterSeq(s, sep string) iter.Seq[string] { return slices.Values(SplitAfter(s, sep)) }

func FieldsSeq(s string) iter.Seq[string] { return slices.Values(Fields(s)) }

func FieldsFuncSeq(s string, f func(rune) bool) iter.Seq[string] {
	return slices.Values(FieldsFunc(s, f))
}

func Lines(s string) iter.Seq[string] { return slices.Values(lines(s)) }

//js:inline
func Clone(s string) string { return s }

//js:inline
func Compare(a, b string) int { return cmp.Compare(a, b) }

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

// ToTitle is wrong for a few letters, such as the single character for dž.
//
//js:inline
func ToTitle(s string) string { return ToUpper(s) }

func Replace(s, old, new string, n int) string {
	parts := Split(s, old)
	if old == "" {
		parts = append(append([]string{""}, parts...), "") // also at both ends
	}
	return Join(limit(parts, n+1, old), new)
}

func ReplaceAll(s, old, new string) string { return Replace(s, old, new, -1) }

func ToValidUTF8(s, replacement string) string {
	half := js.Global().Get("RegExp").New(`[\ud800-\udfff]+`, "gu")
	return js.ValueOf(s).Call("replace", half, func() string { return replacement }).String()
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

func CutLast(s, sep string) (before, after string, found bool) {
	if i := LastIndex(s, sep); i >= 0 {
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

func isSpace(r rune) bool {
	return r == ' ' || r >= '\t' && r <= '\r' || r == 0x85 || r == 0xa0 ||
		r >= 0x1680 && (r == 0x1680 || r >= 0x2000 && r <= 0x200a || r == 0x2028 || r == 0x2029 || r == 0x202f || r == 0x205f || r == 0x3000)
}

func Fields(s string) []string { return FieldsFunc(s, isSpace) }

func FieldsFunc(s string, f func(rune) bool) []string {
	var out []string
	word := ""
	for _, r := range s {
		if f(r) {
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

//js:inline
func ContainsFunc(s string, f func(rune) bool) bool { return IndexFunc(s, f) >= 0 }

func LastIndexFunc(s string, f func(rune) bool) int {
	last := -1
	for i, r := range s {
		if f(r) {
			last = i
		}
	}
	return last
}

func LastIndexAny(s, chars string) int {
	return LastIndexFunc(s, func(r rune) bool { return ContainsRune(chars, r) })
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
