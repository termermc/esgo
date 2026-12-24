# Examples

Go code next to the JavaScript that esgo must produce from it. The tests compile each example and compare the result exactly, except for lines that are only a comment, which esgo does not output. Expected output is for production builds, so it has no runtime checks.

- `discrete/`: one feature each. `main.go` and `expected/main.js` must print the same thing.
- `components/`: components adapted from Remix's demos.
- `ui/`: the package that components use. It renders HTML in native Go, and updates the page in a browser.
- `dom/`: a minimal stand-in for typed browser APIs.
- `app/`: a small fullstack program that shows all the components.
- `hot_test.go`: edits a program while it runs in a browser.
- `browser/`: tests of `ui` and the components, which run in a browser.
- `rejected/`: valid Go that esgo should refuse to compile, with the expected errors in `// want` comments.
- `development/`: output of a development build, with runtime checks and unused code.

Run with `go test ./...`. This needs Node, and Chrome for the browser tests, which are skipped without it.

To see the components in a browser, run `go run ./app` and open <http://localhost:8080>. The server compiles the page's JavaScript itself with [`hot`](../hot), so the page updates when you edit a component. The first HTML comes from native Go, so it only changes after restarting the server.

To see the output for an example:

```sh
go run pkg.termer.net/esgo/compiler/cmd/esgo -o /tmp/out ./discrete/slices
```

Add `-watch` to keep compiling as you edit, and `-dev` for runtime checks and source maps.

Add `-bundle` for a production build with few, small files. Their names contain hashes, and `manifest.json` says which file each package is in.
