package main

import (
	"strconv"
	"strings"
)

func main() {
	constantChars()
	s := "hello, world"
	println(len(s), s[1], s[:5], s[7:], s[3:5])
	println(strings.ToUpper(s), strings.Contains(s, "wor"), strings.Index(s, "o"), strings.LastIndex(s, "o"))
	parts := strings.Split("a/b/c", "/")
	println(len(parts), strings.Join(parts, "-"))
	before, after, found := strings.Cut("key=value=x", "=")
	println(before, after, found)
	before, after, found = strings.Cut("nothing", "=")
	println(before, after == "", found)
	println(strings.TrimPrefix("foobar", "foo"), strings.TrimSuffix("foobar", "bar"), strings.TrimPrefix("x", "y"))
	println(strings.HasPrefix(s, "hell"), strings.HasSuffix(s, "x"), strings.Repeat("ab", 3))
	println(strings.ReplaceAll("aXbXc", "X", "--"), strings.TrimSpace("  hi  ")+"|")
	println(len(strings.Fields("  a b\tc\n d ")), strings.Count("cheese", "e"), strings.EqualFold("Go", "GO"))
	if rest, ok := strings.CutPrefix("prefix-rest", "prefix-"); ok {
		println(rest)
	}
	var b strings.Builder
	for i := range 3 {
		b.WriteString(strconv.Itoa(i))
		b.WriteRune('x')
	}
	println(b.String(), b.Len())
	n, err := strconv.Atoi("123")
	println(n+1, err == nil)
	_, err = strconv.Atoi("12a")
	println(err.Error())
	count := 0
	for _, r := range "a😀é" {
		count += int(r)
	}
	println(count)
	total := ""
	for i, r := range "abc" {
		if r == 'b' {
			continue
		}
		total += strconv.Itoa(i) + string(r)
	}
	println(total)
	println("a" < "b", "abc" == "ab"+"c", "x"+"y")
	for i := range "abc" {
		println(i)
	}
	const greeting = "hi"
	println(greeting + " there")
	c := s[0]
	c += 1
	println(string(rune(c)), "quote\"d\n\ttab\\ \u2028 ${x}")
	println(strconv.FormatBool(true))
}

// constantChars uses characters that are constants after inlining.
func constantChars() {
	s := "a\"b\\c\nd\x00e'f`g${h}"
	println(strings.IndexByte(s, '"'), strings.IndexByte(s, '\\'), strings.IndexByte(s, '\n'), strings.IndexByte(s, 0))
	println(strings.LastIndexByte(s, '\''), strings.IndexByte(s, '`'), strings.IndexByte(s, '$'), strings.IndexByte(s, 'z'))
	println(strings.IndexRune("a\u2028", '\u2028'), strings.IndexRune("a\u00e9", '\u00e9'), strings.IndexRune("a\U0001f600", '\U0001f600'))
}
