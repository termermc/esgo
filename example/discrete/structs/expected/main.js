function older(u) {
  u = { ...u, Address: { ...u.Address } }
  u.Age++
  return u
}

function describe(u, change) {
  u = { ...u, Address: { ...u.Address } }
  change()
  return u.Name
}

function User_Label(u) {
  return u.Name + " (" + u.Address.City + ")"
}

function User_Rename(u, name) {
  u.Name = name
}

function main() {
  const a = { Name: "Ann", Age: 30, Address: { City: "Oslo" }, Manager: null }

  const b = { ...a, Address: { ...a.Address } }
  b.Name = "Bea"
  b.Address.City = "Rome"
  b.Manager = a
  console.log(User_Label(a), User_Label(b), b.Manager.Name)

  const c = older(a)
  console.log(a.Age, c.Age)

  console.log(describe(a, () => { a.Name = "Changed" }), a.Name)

  const p = a
  User_Rename(p, "Anna")
  console.log(a.Name, b.Manager.Name, b.Name)

  Object.assign(p, { Name: "Zed", Age: 0, Address: { City: "" }, Manager: null })
  console.log(a.Name, b.Manager.Name)
}

main()
