package main

type User struct{ Name string }

func (u User) String() string { return u.Name }

func at(names []string, i int) string { return names[i] }

func half(n, by int) int { return n / by }

// Not used, but development builds keep it.
func unused() {}

func main() {
	names := []string{"Ann", "Bob"}
	println(at(names, 1), half(9, 2))

	var v any = "text"
	println(v.(string), User{"Cy"}.Name)
}
