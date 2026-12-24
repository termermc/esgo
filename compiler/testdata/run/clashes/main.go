// Package main checks for interfaces whose methods have the same names as others
// that have different signatures.
package main

import "pkg.termer.net/esgo/compiler/testdata/run/clashes/other"

type getter[T any] interface{ Get() T }

type num struct{ n int }

func (n *num) Get() int { return n.n }

type str struct{ s string }

func (s *str) Get() string { return s.s }

type box[T any] struct{ v T }

func (b *box[T]) Get() T { return b.v }

type quiet struct{ closed bool }

func (q *quiet) Close() { q.closed = true }

type loud struct{ n int }

func (l *loud) Close() error { return nil }

type set struct{ n int }

func (s *set) Set(a string, b int) { s.n = b }

type mine struct{ n int }

func (m *mine) id() int { return m.n }

// ID is not a struct, so it is wrapped.
type ID int

func (i ID) Close() int { return int(i) }

type bytes struct{ n int }

func (b *bytes) Write(p []uint8, more ...any) (n int, err error) { return b.n, nil }

type runes struct{ n int }

func (r *runes) Write(p []rune) (int, error) { return r.n, nil }

type embeds struct{ *quiet }

func kind(v any) string {
	switch v := v.(type) {
	case getter[string]:
		return "string " + v.Get()
	case getter[int]:
		println(v.Get())
		return "int"
	case interface{ Close() error }:
		return "Close() error"
	case interface{ Close() int }:
		println(v.Close())
		return "Close() int"
	case interface {
		Close()
	}:
		v.Close()
		return "Close()"
	case interface{ Set(string) }:
		return "Set(string)"
	case interface{ id() int }:
		return "id"
	case interface {
		Write([]byte, ...interface{}) (int, error)
	}:
		n, _ := v.Write(nil)
		println(n)
		return "Write bytes"
	case interface{ Write([]int32) (int, error) }:
		return "Write runes"
	}
	return "none"
}

func main() {
	m := &mine{2}
	for _, v := range []any{&num{1}, &str{"a"}, &box[string]{"b"}, &quiet{}, &loud{1}, &set{1}, m, ID(5), &bytes{3}, &runes{4}, &embeds{&quiet{}}, other.New(), nil, "x"} {
		println(kind(v))
	}
	println(other.ID(other.New()), other.ID(m), m.id())
	g, ok := any(&num{3}).(getter[int])
	println(ok, g.Get())
}
