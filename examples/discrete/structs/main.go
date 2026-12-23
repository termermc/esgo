package main

type Address struct{ City string }

type User struct {
	Name    string
	Age     int
	Address Address
	Manager *User
}

// Changes its parameter, so it copies it on entry.
func older(u User) User {
	u.Age++
	return u
}

// Uses its parameter after calling other code, which could change the caller's
// struct, so it copies it on entry.
func describe(u User, change func()) string {
	change()
	return u.Name
}

// Only reads its receiver, so nothing is copied.
func (u User) Label() string {
	return u.Name + " (" + u.Address.City + ")"
}

func (u *User) Rename(name string) {
	u.Name = name
}

func main() {
	a := User{Name: "Ann", Age: 30, Address: Address{City: "Oslo"}}

	b := a
	b.Name = "Bea"
	b.Address.City = "Rome"
	b.Manager = &a
	println(a.Label(), b.Label(), b.Manager.Name)

	c := older(a)
	println(a.Age, c.Age)

	println(describe(a, func() { a.Name = "Changed" }), a.Name)

	p := &a
	p.Rename("Anna")
	println(a.Name, b.Manager.Name, b.Name)

	// Assigning through a pointer replaces the contents, not the object.
	*p = User{Name: "Zed"}
	println(a.Name, b.Manager.Name)
}
