// Nothing stores a User or ID in an interface, so there are no classes.
function User_Name(u) { return u.First }

function ID_Name(id) { return "some ID" }

function First(s, T_zero) {
  if (s.length === 0) {
    const zero = T_zero()
    return zero
  }
  return s[0]
}

function SayName(n, T_Name) {
  console.log("I am " + T_Name(n))
}

function SayAll(ns, T_Name) {
  for (const n of ns) {
    SayName(n, T_Name)
  }
}

function Map$(s, f) {
  const out = []
  for (const v of s) {
    out.push(f(v))
  }
  return out
}

function main() {
  console.log(First(["a", "b"], () => ""), First([], () => 0), First([], () => ({ First: "" })).First === "")
  SayAll([{ First: "Ann" }, { First: "Bob" }], User_Name)
  SayName(7, ID_Name)
  console.log(Map$([1, 2], (n) => "x").length)
}

main()
