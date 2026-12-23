import { Chan } from "./polyfills.js"

async function produce(n, out) {
  for (let i = 0; i < n; i++) {
    await out.send(i * 10)
  }
  out.close()
}

async function main() {
  const ch = new Chan(0, () => 0)
  produce(3, ch)
  for await (const v of ch) {
    console.log(v)
  }

  const done = new Chan(1, () => "")
  ;(async () => { await done.send("finished") })()
  console.log((await done.recv())[0])

  const [v, ok] = await ch.recv()
  console.log(v, ok)
}

await main()
