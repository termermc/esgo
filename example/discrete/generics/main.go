package main

type Namable interface{ Name() string }

type User struct{ First string }

func (u User) Name() string { return u.First }

type ID int

func (id ID) Name() string { return "some ID" }

// Needs a zero value for T, so it takes one as a hidden argument.
func First[T any](s []T) T {
	if len(s) == 0 {
		var zero T
		return zero
	}
	return s[0]
}

// Calls a method on T, so it takes the method as a hidden argument.
func SayName[T Namable](n T) {
	println("I am " + n.Name())
}

// Passes its hidden argument along.
func SayAll[T Namable](ns []T) {
	for _, n := range ns {
		SayName(n)
	}
}

// Needs nothing, so it has no hidden arguments.
func Map[T, U any](s []T, f func(T) U) []U {
	var out []U
	for _, v := range s {
		out = append(out, f(v))
	}
	return out
}

func main() {
	println(First([]string{"a", "b"}), First([]int{}), First([]User{}).First == "")
	SayAll([]User{{"Ann"}, {"Bob"}})
	SayName(ID(7))
	println(len(Map([]int{1, 2}, func(n int) string { return "x" })))
}
