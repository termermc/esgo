function Store_Add(s, key) {
  if (s.Counts == null) {
    s.Counts = new Map()
  }
  s.Counts.set(key, (s.Counts.get(key) ?? 0) + 1)
}

function main() {
  const s = { Counts: null, Users: null, Tags: [] }
  console.log(s.Counts?.get("a") ?? 0, s.Counts?.size ?? 0, s.Tags.length)

  Store_Add(s, "a")
  Store_Add(s, "a")
  console.log(s.Counts?.get("a") ?? 0, s.Counts?.size ?? 0)

  if (!s.Counts?.has("b")) {
    console.log("no b")
  }

  s.Users = new Map([["ann", { Name: "Ann" }]])
  const bob = s.Users?.get("bob") ?? null
  console.log(bob == null, s.Users.get("ann").Name)

  s.Counts?.delete("a")
  for (const tag of s.Tags) {
    console.log(tag)
  }
  console.log(s.Counts?.size ?? 0)
}

main()
