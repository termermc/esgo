import * as errors from "./errors.js"

const ErrOffline = errors.New("offline")

function NotFoundError_Error(e) { return "not found: " + e.Path }

class NotFoundError {
  constructor(Path) { this.Path = Path }
  Error() { return NotFoundError_Error(this) }
}

function load(path) {
  switch (path) {
    case "/":
      return ["home", null]
    case "/slow":
      return ["", ErrOffline]
  }
  return ["", new NotFoundError(path)]
}

function main() {
  for (const path of ["/", "/slow", "/nope"]) {
    const [page, err] = load(path)
    if (err == null) {
      console.log("ok", page)
    } else if (errors.Is(err, ErrOffline)) {
      console.log("retry", err.Error())
    } else {
      const [nf, ok] = errors.AsType(err, NotFoundError)
      if (ok) {
        console.log("missing", nf.Path, "-", err.Error())
      }
    }
  }
}

main()
