package main

import (
	"strconv"
	"strings"
)

func main() {
	parts := strings.Split("users/42/posts", "/")
	println(len(parts), parts[1])
	for i, part := range parts {
		println(i, strings.ToUpper(part))
	}

	title := strings.TrimSpace("  Hello, gophers  ")
	if strings.HasPrefix(title, "Hello") {
		println(title[7:])
	}

	for _, r := range "héllo" {
		if r > 127 {
			println("non-ASCII: " + string(r))
		}
	}

	println("count: " + strconv.Itoa(len(title)))
}
