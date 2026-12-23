# Examples

Go code next to the JavaScript we want esgo to produce from it. The JavaScript is written by hand, since the compiler does not exist yet. Expected output is for production builds, so it has no runtime checks.

- `discrete/`: one feature each. `main.go` and `expected/main.js` must print the same thing.
- `components/`: components adapted from Remix's demos. The first render must match the HTML that native Go produces, and the JavaScript is then driven through clicks, timers, and events.
- `rejected/`: valid Go that esgo should refuse to compile, with the expected errors in `// want` comments. Nothing checks these yet.
- `meta/`, `dom/`, `ui/`: minimal stand-ins. `ui/ui.js` is a hand-written test helper, not expected output.

Run with `go test ./...`. This needs Node.
