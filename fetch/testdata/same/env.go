//go:build !js

package main

import "os"

func env(name string) string { return os.Getenv(name) }
