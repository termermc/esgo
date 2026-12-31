// Command structconv converts between struct types.
package main

type Point struct{ X, Y int }

type User struct {
	Name string
	At   Point
	Tags []string
	Next *User
}

func (u User) String() string { return "user " + u.Name }

type Row User

func (r Row) String() string { return "row " + r.Name }

type Plain User

type Pair[T any] struct{ A, B T }

type Size struct {
	A int `json:"a"`
	B int
}

func newUser() User { return User{Name: "made"} }

func describe(s interface{ String() string }) string { return s.String() }

func rename(r Row) string {
	r.Name += "!"
	r.At.X++
	return r.Name
}

func main() {
	u := User{Name: "Ann", At: Point{1, 2}, Tags: []string{"t"}}
	u.Next = &u
	r := Row(u)
	r.Name, r.At.X = "Bob", 9
	println(u.Name, u.At.X, r.Name, r.At.X, r.Tags[0], r.Next == &u)
	println(describe(u), describe(r), describe(Row(u)), describe(User(Plain(r))))

	p := Plain(u)
	u.At.Y = 7
	u.Name = "Changed"
	println(p.Name, p.At.Y, User(p).Name)
	println(rename(Row(u)), u.Name, u.At.X)
	println(Row(newUser()).String(), Plain(newUser()).Name)

	ptr := &u
	*ptr = User(r)
	r.At.X = 0
	println(u.Name, u.At.X, Row(*ptr).At.X)

	pair := Pair[int]{1, 2}
	s := Size(pair)
	s.A = 5
	anon := struct{ A, B int }(s)
	println(pair.A, s.A, anon.A, anon.B, Pair[int](anon) == Pair[int]{5, 2})
	rows := []Row{Row(u), Row(p)}
	rows[0].Name = "first"
	println(u.Name, rows[0].Name, rows[1].Name)
}
