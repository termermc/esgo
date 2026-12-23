// There are no static imports of settings or charts.
import { dyn } from "./polyfills.js"

async function reset() {
  {
    const settings = await import("./settings.js")
    settings.Reset()
  }
}

// p is copied, because the caller could change it during the wait.
async function show(p) {
  p = { ...p }
  let text = ""
  const err = await dyn(import("./settings.js"), (settings) => {
    text = settings.Show(p)
  })
  return [text, err]
}

async function both(p) {
  p = { ...p }
  {
    const [charts, settings] = await Promise.all([import("./charts.js"), import("./settings.js")])
    const title = settings.Show(p)
    console.log(title, charts.Bar(1))
  }
}

async function bar(n) {
  ;((charts) => {
    if (n > 3) {
      console.log("too long")
      return
    }
    console.log(charts.Bar(n))
  })(await import("./charts.js"))
}

async function main() {
  const p = { Title: "Items", Items: new Array(3).fill(0) }
  console.log("start")
  const [text, err] = await show(p)
  console.log(text, err == null)
  await reset()
  await both(p)
  await bar(2)
  await bar(5)
}

await main()
