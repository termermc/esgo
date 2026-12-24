package js

var reserved = map[string]bool{}

func init() {
	for _, w := range []string{
		"await", "break", "case", "catch", "class", "const", "continue", "debugger", "default",
		"delete", "do", "else", "enum", "export", "extends", "false", "finally", "for", "function",
		"if", "implements", "import", "in", "instanceof", "interface", "let", "new", "null",
		"package", "private", "protected", "public", "return", "static", "super", "switch", "this",
		"throw", "true", "try", "typeof", "var", "void", "while", "with", "yield", "arguments",
		"eval", "of", "as", "undefined", "NaN", "Infinity",
	} {
		reserved[w] = true
	}
	// Globals that generated code uses.
	for _, w := range []string{
		"Array", "Error", "Map", "Math", "Number", "Object", "Promise", "String", "Symbol",
		"TextDecoder", "TextEncoder", "console", "globalThis",
	} {
		reserved[w] = true
	}
}

// SafeName returns name, changed if JavaScript or generated code needs it.
func SafeName(name string) string {
	if reserved[name] {
		return name + "$"
	}
	return name
}
