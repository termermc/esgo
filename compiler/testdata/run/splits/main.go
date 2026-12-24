// Command splits tests functions that split, replace, and search strings.
package main

import (
	"slices"
	"strings"
	"time"
)

func show(name string, list []string) { println(name, len(list), "["+strings.Join(list, "|")+"]") }

func vowel(r rune) bool { return strings.ContainsRune("aeiou", r) }

func get(s string) string {
	println("get", s)
	return s
}

func find(s, line string) int {
	n := 0
	for l := range strings.Lines(s) {
		if l == line {
			return n
		}
		n++
	}
	return -1
}

func main() {
	for _, s := range []string{"", "a", "aaa", "ab", "a,b,c", ",", "a,,b,", "a😀b", "\n", "a\nb\n\nc", "$&"} {
		for _, sep := range []string{"", ",", "a", "aa", "\n", "$"} {
			show("split", strings.Split(s, sep))
			show("after", strings.SplitAfter(s, sep))
			println(strings.ReplaceAll(s, sep, "$&"), strings.ReplaceAll(s, sep, ""))
			for _, n := range []int{-2, -1, 0, 1, 2, 3, 9} {
				show("n", strings.SplitN(s, sep, n))
				show("after n", strings.SplitAfterN(s, sep, n))
				println(strings.Replace(s, sep, "$$", n))
			}
			show("seq", slices.Collect(strings.SplitSeq(s, sep)))
			show("after seq", slices.Collect(strings.SplitAfterSeq(s, sep)))
			before, after, ok := strings.CutLast(s, sep)
			println(before, after, ok, strings.LastIndexAny(s, sep))
		}
		show("chars", strings.Split(s, ""))
		show("commas", strings.Split(s, ","))
		println(strings.ReplaceAll(s, "a", "x"), strings.ReplaceAll(s, "a", "$&"), strings.ReplaceAll(s, "a", get("y$$")))
		println(strings.Replace(s, "a", "x", 1), strings.Replace(s, "a", "$&", 1), strings.Replace(s, "a", "x", -1), strings.Replace(s, "a", "x", 0), strings.Replace(s, "", "x", 1))
		show("lines", slices.Collect(strings.Lines(s)))
		for l := range strings.Lines(s) {
			println("line", strings.TrimSuffix(l, "\n"))
		}
	}
	println(find("a\nb\nc", "b\n"), find("a", "b"))

	text := "  one two\u2003three\u3000four\u00a0five\n"
	show("fields", strings.Fields(text))
	show("func", strings.FieldsFunc("banana split", vowel))
	for f := range strings.FieldsSeq(text) {
		if f == "three" {
			continue
		}
		time.Sleep(1) // the loop can wait
		println(f)
	}
	for f := range strings.FieldsFuncSeq("banana split", vowel) {
		println(f)
	}
outer:
	for a := range strings.SplitSeq("a b,c d", ",") {
		for b := range strings.SplitAfterSeq(a, " ") {
			if b == "c " {
				break outer
			}
			println(b)
		}
	}
	for range strings.SplitSeq("a,b", ",") {
		println("again")
	}
	var last string
	for last = range strings.SplitSeq("a,b", ",") {
	}
	println(last)

	println(strings.Clone("x"), strings.Compare("a", "b"), strings.Compare("b", "a"), strings.Compare("a", "a"))
	println(strings.ContainsFunc("xyz", vowel), strings.ContainsFunc("xyza", vowel), strings.LastIndexFunc("banana!", vowel), strings.LastIndexFunc("x", vowel))
	println(strings.LastIndexAny("banana", "bn"), strings.LastIndexAny("x", ""), strings.ToTitle("abc é"), strings.ToValidUTF8("a😀b", "?"))
	split, replace := strings.Split, strings.ReplaceAll
	show("value", split("a😀", ""))
	println(replace("ab", "", "-"))
}
