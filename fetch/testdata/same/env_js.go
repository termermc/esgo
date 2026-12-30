//go:build js

package main

import "syscall/js"

func env(name string) string { return js.Global().Get("process").Get("env").Get(name).String() }
