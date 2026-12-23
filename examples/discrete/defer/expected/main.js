import { GoPanic, runDefers } from "./polyfills.js"

// One unconditional defer and no recover: plain finally.
function cleanup() {
  try {
    console.log("working")
  } finally {
    console.log("closed")
  }
}

function countdown() {
  const $defers = []
  let $panic = null
  try {
    for (let i = 0; i < 3; i++) {
      $defers.push(() => console.log("deferred", i))
    }
    console.log("loop done")
  } catch (e) {
    $panic = e
  }
  runDefers($defers, $panic)
}

// The deferred function calls recover, so it receives the panic state. msg is
// returned after the deferred functions run, so they can change it.
function safely(f) {
  let msg = ""
  const $defers = []
  let $panic = null
  try {
    $defers.push(($p) => {
      const r = $p.recover()
      if (r != null) {
        msg = "recovered: " + r
      }
    })
    f()
    msg = "fine"
  } catch (e) {
    $panic = e
  }
  runDefers($defers, $panic)
  return msg
}

function main() {
  cleanup()
  countdown()
  console.log(safely(() => {}))
  console.log(safely(() => { throw new GoPanic("oh no") }))
}

main()
