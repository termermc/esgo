package main

type User struct{ Name string }

type Store struct {
	Counts map[string]int
	Users  map[string]*User
	Tags   []string
}

func (s *Store) Add(key string) {
	if s.Counts == nil {
		s.Counts = make(map[string]int)
	}
	s.Counts[key]++
}

func main() {
	var s Store
	println(s.Counts["a"], len(s.Counts), len(s.Tags))

	s.Add("a")
	s.Add("a")
	println(s.Counts["a"], len(s.Counts))

	if _, ok := s.Counts["b"]; !ok {
		println("no b")
	}

	s.Users = map[string]*User{"ann": {Name: "Ann"}}
	bob := s.Users["bob"]
	println(bob == nil, s.Users["ann"].Name)

	delete(s.Counts, "a")
	for _, tag := range s.Tags {
		println(tag)
	}
	println(len(s.Counts))
}
