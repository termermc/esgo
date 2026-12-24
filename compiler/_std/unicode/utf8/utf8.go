// Package utf8 is esgo's version of the standard library package. Strings are
// UTF-16 here, so sizes count UTF-16 units.
package utf8

const (
	RuneSelf  = 0x80
	RuneError = '\uFFFD'
	UTFMax    = 4
)

func RuneCountInString(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

func DecodeRuneInString(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return RuneError, 0
}
