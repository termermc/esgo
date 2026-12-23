function User_Name(u) { return u.First + " " + u.Last }
function User_Initials(u) { return u.First.slice(0, 1) + u.Last.slice(0, 1) }

// Production output: there is no forwarder for Initials, because no interface
// in the program has that method.
class User {
  constructor(First, Last) { this.First = First; this.Last = Last }
  Name() { return User_Name(this) }
}

function Tag_Name(t) { return "#" + t }

class Tag {
  constructor($v) { this.$v = $v }
  Name() { return Tag_Name(this.$v) }
}

function Team_Name(t) { return "team" }

class Team {
  constructor(Size) { this.Size = Size }
  Name() { return Team_Name(this) }
}

function describe(n) {
  if (n instanceof Team && n.Size > 1) {
    return "a big team"
  }
  return n.Name()
}

function main() {
  const ann = new User("Ann", "Lee")
  console.log(User_Name(ann), User_Initials(ann))

  const tag = "go"
  console.log(Tag_Name(tag))

  for (const n of [ann, new Tag(tag), new Team(1), new Team(5)]) {
    console.log(describe(n))
  }
}

main()
