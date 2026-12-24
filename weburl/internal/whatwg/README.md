# whatwg

A copy of the `url` package of [whatwg-url](https://github.com/nationallibraryofnorway/whatwg-url) v0.9.2, under the Apache License 2.0 (see LICENSE).

It is changed from the original:

- The options for parsing in ways the URL standard does not have are removed, as are canonicalization, the lossless query, and other additions to the standard's API.
- Validation errors that do not stop the parser are not reported.
- `Origin`, `NewSearchParams` and `SearchParams.All` and `Len` are added.
- `Url` is named `URL`.
