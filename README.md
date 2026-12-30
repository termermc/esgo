# esgo
Go-to-JavaScript compiler designed for small browser bundles.

The goal is for the output JavaScript to be as syntactically similar to the source Go as possible.
To achieve this, certain Go semantics are not preserved:

 - Strings are native JavaScript strings
 - Slices are JavaScript arrays by default
 - Standard library functions and modules are translated into their closest JavaScript API equivalent
 - Go module imports are translated into ES module imports

Non-goals:
 - Full Go compatibility
 - Compiling existing programs to JavaScript
 - Emitting TypeScript
 - Writing libraries to be consumed by JavaScript
 - Making existing code not meant for esgo work out-of-the-box

## Status

This is alpha-quality software and needs a lot of work and documentation. Use at your own risk until a 1.0 release.
