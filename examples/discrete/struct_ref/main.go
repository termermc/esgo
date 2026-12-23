package main

// Filtering stores each struct in a second slice. Something could later modify
// it through either slice, so the default has to copy.

type Todo struct {
	Title string
	Done  bool
}

func open(todos []Todo) []Todo {
	var out []Todo
	for _, todo := range todos {
		if !todo.Done {
			out = append(out, todo)
		}
	}
	return out
}

// The annotation opts the type out of copying.
//
//js:ref
type Note struct {
	Title string
	Done  bool
}

func openNotes(notes []Note) []Note {
	var out []Note
	for _, note := range notes {
		if !note.Done {
			out = append(out, note)
		}
	}
	return out
}

func main() {
	todos := []Todo{{Title: "write"}, {Title: "read", Done: true}, {Title: "test"}}
	println(len(open(todos)))

	notes := []Note{{Title: "write"}, {Title: "read", Done: true}}
	println(len(openNotes(notes)))
}
