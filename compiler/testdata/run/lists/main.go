// Command lists tests functions of package slices.
package main

import (
	"cmp"
	"math"
	"slices"
	"strconv"
)

type user struct {
	name string
	age  int
}

func byAge(a, b user) int { return cmp.Compare(a.age, b.age) }

func byAgePtr(a, b *user) int { return cmp.Compare(a.age, b.age) }

func show(name string, list []int) {
	text := name + ":"
	for _, v := range list {
		text += " " + strconv.Itoa(v)
	}
	println(text, len(list))
}

func panics(f func()) {
	defer func() { println(recover() != nil) }()
	f()
}

func main() {
	a, b := []int{1, 2, 3, 5, 8}, []int{1, 2, 4}
	println(slices.EqualFunc(a, a, func(x, y int) bool { return x == y }), slices.EqualFunc(a, b, func(x, y int) bool { return true }))
	println(slices.EqualFunc(b, []string{"1", "2", "4"}, func(x int, y string) bool { return strconv.Itoa(x) == y }))
	println(slices.Compare(a, b), slices.Compare(b, a), slices.Compare(a, a), slices.Compare(a[:2], a), slices.Compare(a, a[:2]), slices.Compare([]int{}, nil))
	println(slices.Compare([]float64{math.NaN()}, []float64{1}), slices.CompareFunc(a, []string{"1", "9"}, func(x int, y string) int { return cmp.Compare(strconv.Itoa(x), y) }))
	println(slices.IsSorted(a), slices.IsSorted([]int{2, 1}), slices.IsSorted([]int{}), slices.IsSorted([]float64{1, math.NaN()}), slices.IsSortedFunc(a, func(x, y int) int { return y - x }))
	for x := range 10 {
		i, ok := slices.BinarySearch(a, x)
		println(x, i, ok)
	}
	i, ok := slices.BinarySearchFunc([]user{{"a", 1}, {"b", 3}}, 3, func(u user, age int) int { return u.age - age })
	println(i, ok)

	c := []int{1, 1, 2, 2, 1, 3, 13}
	show("compact", slices.CompactFunc(slices.Clone(c), func(x, y int) bool { return x%10 == y%10 }))
	show("replace", slices.Replace(slices.Clone(a), 1, 3, 9))
	show("replace", slices.Replace(slices.Clone(a), 0, 0, 7, 8, 9))
	n := 2
	show("replace", slices.Replace(slices.Clone(a), n, n+1, b...))
	show("replace", slices.Replace(slices.Clone(a), n, len(a)))
	show("repeat", slices.Repeat(b, 3))
	show("repeat", slices.Repeat(b, 0))
	show("append", slices.AppendSeq([]int{0}, slices.Values(a)))
	grown := slices.AppendSeq(b, slices.Values(a))
	grown[0] = 100
	show("b", b)

	for part := range slices.Chunk(a, 2) {
		show("chunk", part)
	}
	for part := range slices.Chunk(a, 9) {
		own := slices.Clone(part)
		own[0]++
		show("chunk", own)
	}
	for range slices.Chunk([]int{}, 2) {
		println("never")
	}
	chunks := slices.Collect(slices.Chunk([]string{"a", "b", "c"}, 2))
	println(len(chunks), chunks[1][0])
	panics(func() {
		for range slices.Chunk(a, 0) {
		}
	})
	panics(func() { println(len(slices.Repeat(a, -1))) })
	panics(func() { println(slices.MaxFunc([]int{}, func(a, b int) int { return 0 })) })

	users := []user{{"a", 3}, {"b", 5}, {"c", 5}, {"d", 1}, {"e", 1}}
	oldest := slices.MaxFunc(users, byAge)
	oldest.name = "changed"
	println(oldest.name, oldest.age, users[1].name, slices.MinFunc(users, byAge).name)
	println(slices.EqualFunc(users, users, func(a, b user) bool { return a.name == b.name }), slices.IsSortedFunc(users, byAge))
	for _, u := range slices.SortedStableFunc(slices.Values([]*user{&users[0], &users[1], &users[2], &users[3], &users[4]}), byAgePtr) {
		println(u.name, u.age)
	}
	for _, u := range slices.CompactFunc(slices.Clone(users), func(a, b user) bool { return a.age == b.age }) {
		println(u.name)
	}
	for part := range slices.Chunk(users, 3) {
		println(len(part), part[0].name)
	}
	pointers := []*user{&users[0], &users[1]}
	println(slices.MaxFunc(pointers, byAgePtr) == &users[1], len(slices.Repeat(pointers, 2)), slices.Repeat(pointers, 2)[2] == pointers[0])
	replaced := slices.Replace(slices.Clone(pointers), 0, 1, &user{"new", 9})
	println(replaced[0].name, pointers[0].name)
}
