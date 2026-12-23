# Examples

Go code next to the JavaScript that esgo must produce from it. The tests compile each example and compare the result exactly, except for lines that are only a comment, which esgo does not output. Expected output is for production builds, so it has no runtime checks.

- `discrete/`: one feature each. `main.go` and `expected/main.js` must print the same thing.
- `components/`: components adapted from Remix's demos. The first render must match the HTML that native Go produces, and the JavaScript is then driven through clicks, timers, and events.
- `rejected/`: valid Go that esgo should refuse to compile, with the expected errors in `// want` comments.
- `development/`: output of a development build, with runtime checks and unused code.
- `dom/`, `ui/`: minimal stand-ins. `ui/ui.js` is a hand-written test helper, not expected output.

Run with `go test ./...`. This needs Node.

To see the output for an example:

```sh
go run pkg.termer.net/esgo/compiler/cmd/esgo -o /tmp/out ./discrete/slices
```

The components also need `ui` mapped to its hand-written JavaScript, because `ui.go` can only render HTML on the server and is not meant to be compiled:

```sh
go run pkg.termer.net/esgo/compiler/cmd/esgo -external pkg.termer.net/esgo/examples/ui=../../../ui/ui.js -o /tmp/out ./components/messages
```

The URL is written into the output's `import` as it is, so it must be correct relative to where the output is served from.

Add `-watch` to keep compiling as you edit.
