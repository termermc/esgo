package main

import (
	"cmp"
	"errors"
	"math"
	"slices"
)

type user struct {
	name, nick string
	age        int
	next       *user
}

type level int

func say(s string) string {
	println("say", s)
	return s
}

func first[T comparable](a, b T) T { return cmp.Or(a, b) }

func main() {
	u := user{nick: "nick"}
	println(cmp.Or(u.name, u.nick, "none"), cmp.Or(u.name, "none"), cmp.Or(u.name) == "", cmp.Or[int]())
	println(cmp.Or(u.age, 3)+1, cmp.Or(level(0), level(2)), cmp.Or(false, u.age == 0), cmp.Or(0, 0))
	println(cmp.Or(say(""), "a"), cmp.Or(say("b"), say("c")), cmp.Or("d", say("e")))
	println(cmp.Or(u.next, &u).nick, cmp.Or(u.next, nil) == nil)
	println(cmp.Or(0, 1.5), math.IsNaN(cmp.Or(math.NaN(), 1)), first("", "f"), first(4, 5))

	// Values in interfaces are not nil, even if they are zero.
	println(cmp.Or[any](nil, "", "g") == "", cmp.Or[any](nil, 0, 1) == 0)
	var err error
	a, b := errors.New("a"), errors.New("b")
	println(cmp.Or(err, a, b) == a, cmp.Or(err, errors.New("c")).Error())

	counts := map[string]int{"x": 0}
	println(cmp.Or(counts["y"], counts[say("x")], 6))
	println(cmp.Or(counts["x"], counts["y"], 7), cmp.Or(cmp.Or(counts["x"], 0), 8))
	println(cmp.Or(u.name != "" && u.age > 0, u.nick != ""), !cmp.Or(false, false))
	println(cmp.Or(cmp.Compare(1, 1), cmp.Compare(len(say("one")), 3)), cmp.Or(cmp.Compare(2, 1), cmp.Compare(len(say("two")), 0)))
	list := []string{"", "h", "i"}
	println(cmp.Or(list...))

	users := []user{{name: "b", age: 2}, {name: "a", age: 2}, {name: "c", age: 1}, {name: "a", age: 1}}
	slices.SortFunc(users, func(a, b user) int {
		return cmp.Or(-cmp.Compare(a.age, b.age), cmp.Compare(a.name, b.name))
	})
	for _, u := range users {
		println(u.age, u.name)
	}
	slices.SortFunc(users, func(a, b user) int {
		return cmp.Or(cmp.Compare(a.name, b.name), -cmp.Compare(a.age, b.age))
	})
	for _, u := range users {
		println(u.age, u.name)
	}
}
