function open(todos) {
  const out = []
  for (const todo of todos) {
    if (!todo.Done) {
      out.push({ ...todo })
    }
  }
  return out
}

function openRefUse(todos) {
  const out = []
  for (const todo of todos) {
    if (!todo.Done) {
      out.push(todo)
    }
  }
  return out
}

function openRefType(notes) {
  const out = []
  for (const note of notes) {
    if (!note.Done) {
      out.push(note)
    }
  }
  return out
}

function main() {
  const todos = [{ Title: "write", Done: false }, { Title: "read", Done: true }, { Title: "test", Done: false }]
  console.log(open(todos).length, openRefUse(todos).length)

  const notes = [{ Title: "write", Done: false }, { Title: "read", Done: true }]
  console.log(openRefType(notes).length)
}

main()
