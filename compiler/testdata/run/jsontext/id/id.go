// Package id has types with text methods for another package.
package id

import "errors"

// ID is like a UUID.
type ID [4]byte

const digits = "0123456789abcdef"

// AppendText is used instead of MarshalText.
func (id ID) AppendText(b []byte) ([]byte, error) {
	for _, x := range id {
		b = append(b, digits[x>>4], digits[x&15])
	}
	return b, nil
}

// MarshalText is not used by JSON.
func (id ID) MarshalText() ([]byte, error) { return nil, errors.New("unused") }

// ErrLength is for text with the wrong length.
var ErrLength = errors.New("wrong length")

// UnmarshalText reads what AppendText wrote.
func (id *ID) UnmarshalText(text []byte) error {
	if len(text) != 8 {
		return ErrLength
	}
	for i := range id {
		id[i] = digit(text[2*i])<<4 | digit(text[2*i+1])
	}
	return nil
}

func digit(b byte) byte {
	if b >= 'a' {
		return b - 'a' + 10
	}
	return b - '0'
}
