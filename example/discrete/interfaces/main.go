package main

type Namer interface{ Name() string }

type User struct{ First, Last string }

func (u *User) Name() string     { return u.First + " " + u.Last }
func (u *User) Initials() string { return u.First[:1] + u.Last[:1] }

// A bare string in JavaScript, wrapped only when stored in an interface.
type Tag string

func (t Tag) Name() string { return "#" + string(t) }

//js:typed
type Team struct{ Size int }

func (t *Team) Name() string { return "team" }

func describe(n Namer) string {
	if team, ok := n.(*Team); ok && team.Size > 1 {
		return "a big team"
	}
	return n.Name()
}

func main() {
	ann := &User{"Ann", "Lee"}
	println(ann.Name(), ann.Initials())

	tag := Tag("go")
	println(tag.Name())

	for _, n := range []Namer{ann, tag, &Team{Size: 1}, &Team{Size: 5}} {
		println(describe(n))
	}
}
