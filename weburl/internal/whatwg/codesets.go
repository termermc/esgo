/*
 * Copyright 2020 National Library of Norway.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *       http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// Changed from the original: see README.md.

package whatwg

import (
	"strings"
	"unicode/utf8"
)

type PercentEncodeSet struct {
	allBelow rune
	ascii    [128]bool
}

// NewPercentEncodeSet returns a new PercentEncodeSet with the given rune values in the set.
//
// allBelow specifies that all runes below the given value are in the set.
// Explicit values outside the ASCII range are ignored.
func NewPercentEncodeSet(allBelow rune, chars ...rune) *PercentEncodeSet {
	p := &PercentEncodeSet{allBelow: allBelow}
	for _, ch := range chars {
		if ch >= 0 && ch < utf8.RuneSelf {
			p.ascii[ch] = true
		}
	}
	return p
}

// Set returns a new PercentEncodeSet with the given rune values added.
// Values outside the ASCII range are ignored.
func (p *PercentEncodeSet) Set(chars ...rune) *PercentEncodeSet {
	r := &PercentEncodeSet{
		allBelow: p.allBelow,
		ascii:    p.ascii,
	}
	for _, ch := range chars {
		if ch >= 0 && ch < utf8.RuneSelf {
			r.ascii[ch] = true
		}
	}
	return r
}

func (p *PercentEncodeSet) RuneShouldBeEncoded(r rune) bool {
	if r < p.allBelow {
		return true
	}
	if r > 0x7E {
		return true
	}
	return p.ascii[r]
}

func (p *PercentEncodeSet) ByteShouldBeEncoded(b byte) bool {
	if rune(b) < p.allBelow {
		return true
	}
	if b > 0x7E {
		return true
	}
	return p.ascii[b]
}

var C0PercentEncodeSet = NewPercentEncodeSet(0x20)
var C0OrSpacePercentEncodeSet = NewPercentEncodeSet(0x21)
var FragmentPercentEncodeSet = C0OrSpacePercentEncodeSet.Set(0x22, 0x3c, 0x3e, 0x60)
var QueryPercentEncodeSet = C0OrSpacePercentEncodeSet.Set(0x22, 0x23, 0x3c, 0x3e)
var SpecialQueryPercentEncodeSet = QueryPercentEncodeSet.Set(0x27)
var PathPercentEncodeSet = QueryPercentEncodeSet.Set(0x3f, 0x5e, 0x60, 0x7b, 0x7d)
var UserInfoPercentEncodeSet = PathPercentEncodeSet.Set(0x2f, 0x3a, 0x3b, 0x3d, 0x40, 0x5b, 0x5c, 0x5d, 0x7c)

// ComponentPercentEncodeSet has what JavaScript's encodeURIComponent encodes.
var ComponentPercentEncodeSet = UserInfoPercentEncodeSet.Set(0x24, 0x25, 0x26, 0x2B, 0x2C)

// FormPercentEncodeSet extends the component percent-encode set with !, ', (, ), and ~.
// https://url.spec.whatwg.org/#application-x-www-form-urlencoded-percent-encode-set
var FormPercentEncodeSet = ComponentPercentEncodeSet.Set(0x21, 0x27, 0x28, 0x29, 0x7E)

const spacePercentEncoded = "%20"

var forbiddenHostASCII [128]bool
var forbiddenDomainASCII [128]bool

func init() {
	for i := 0x00; i <= 0x1f; i++ {
		forbiddenDomainASCII[byte(i)] = true
	}

	// plus specific punctuation
	for _, b := range []byte{0x00, 0x09, 0x0a, 0x0d, 0x20,
		'#', '/', ':', '<', '>', '?', '@', '[', '\\', ']', '^', '|'} {
		forbiddenHostASCII[b] = true
		forbiddenDomainASCII[b] = true
	}
	for _, b := range []byte{'%', 0x7f} {
		forbiddenDomainASCII[b] = true
	}
}

func isASCIIAlpha[T ByteRune](b T) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

func isASCIIDigit[T ByteRune](b T) bool {
	return b >= '0' && b <= '9'
}

func isASCIIAlphanumericPlus[T ByteRune](b T) bool {
	return isASCIIAlpha(b) || isASCIIDigit(b) || b == '+' || b == '-' || b == '.'
}

type ByteRune interface {
	~byte | ~rune
}

func isHex[T ByteRune](b T) bool {
	return ('0' <= b && b <= '9') ||
		('a' <= b && b <= 'f') ||
		('A' <= b && b <= 'F')
}

func onlyASCIIDigits[T ByteSequence](s T) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b < '0' || b > '9' {
			return false
		}
	}
	return true
}

func onlyASCIIHexDigits[T ByteSequence](s T) bool {
	for i := 0; i < len(s); i++ {
		if !isHex(s[i]) {
			return false
		}
	}
	return true
}

func hasPctXX[T ByteSequence](s T) bool {
	// Scan for a '%' followed by two hex digits.
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '%' && isHex(s[i+1]) && isHex(s[i+2]) {
			return true
		}
	}
	return false
}

type ByteSequence interface {
	~string | ~[]byte
}

func percentEncode(r rune, tr *PercentEncodeSet) []byte {
	var tmp [utf8.UTFMax]byte
	n := utf8.EncodeRune(tmp[:], r)

	// Fast path: no encoding needed.
	if tr == nil || !tr.RuneShouldBeEncoded(r) {
		return tmp[:n]
	}

	// Worst case: each byte becomes 3 bytes: %XX
	out := make([]byte, 0, n*3)
	for i := range n {
		b := tmp[i]
		if !tr.ByteShouldBeEncoded(b) {
			out = append(out, b)
			continue
		}
		out = append(out, '%', upperHex[b>>4], upperHex[b&0x0f])
	}

	return out
}

// percentDecodeInPlace percent-decodes b in-place and returns the resulting subslice.
// It implements the WHATWG-style rule:
// - "%"+2 hex digits => replaced with that byte
// - otherwise '%' is left as-is.
func percentDecodeInPlace(b []byte) []byte {
	w := 0
	for r := 0; r < len(b); r++ {
		if b[r] == '%' && r+2 < len(b) && isHex(b[r+1]) && isHex(b[r+2]) {
			b[w] = (unhex(b[r+1]) << 4) | unhex(b[r+2])
			w++
			r += 2
			continue
		}
		b[w] = b[r]
		w++
	}
	return b[:w]
}

func percentDecode[T ByteSequence](raw T) string {
	if !hasPctXX(raw) {
		return string(raw)
	}
	var out strings.Builder
	out.Grow(len(raw))

	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '%' ||
			i+2 >= len(raw) ||
			!isHex(raw[i+1]) ||
			!isHex(raw[i+2]) {

			out.WriteByte(c)
			continue
		}

		b := (unhex(raw[i+1]) << 4) | unhex(raw[i+2])
		out.WriteByte(b)
		i += 2
	}
	return out.String()
}

// PercentDecode decodes input. It reports whether every percent sign is followed
// by two hexadecimal digits.
func PercentDecode(input string) (string, bool) {
	for i := 0; i < len(input); i++ {
		if input[i] == '%' && (i+2 >= len(input) || !isHex(input[i+1]) || !isHex(input[i+2])) {
			return "", false
		}
	}
	return percentDecode(input), true
}

func unhex[T ByteRune](c T) T {
	switch {
	case '0' <= c && c <= '9':
		return c - '0'
	case 'a' <= c && c <= 'f':
		return c - 'a' + 10
	case 'A' <= c && c <= 'F':
		return c - 'A' + 10
	}
	return 0
}

const upperHex = "0123456789ABCDEF"

// appendPercentEncoded appends r to dst, percent-encoding bytes as required by tr.
func appendPercentEncoded(dst []byte, r rune, set *PercentEncodeSet) []byte {
	if set == nil {
		return utf8.AppendRune(dst, r)
	}

	// ASCII fast path: decide on the single byte.
	if r < utf8.RuneSelf {
		b := byte(r)
		if !set.ByteShouldBeEncoded(b) {
			return append(dst, b)
		}
		return append(dst, '%', upperHex[b>>4], upperHex[b&0x0f])
	}

	// Non-ASCII: UTF-8 encode then decide per byte.
	var tmp [utf8.UTFMax]byte
	n := utf8.EncodeRune(tmp[:], r)
	for i := 0; i < n; i++ {
		b := tmp[i]
		if !set.ByteShouldBeEncoded(b) {
			dst = append(dst, b)
		} else {
			dst = append(dst, '%', upperHex[b>>4], upperHex[b&0x0f])
		}
	}
	return dst
}

func PercentEncode[T ByteSequence](input T, tr *PercentEncodeSet) string {
	length := len(input)
	if tr == nil {
		length *= 3
	} else {
		for i := 0; i < len(input); i++ {
			if tr.ByteShouldBeEncoded(input[i]) {
				length += 2
			}
		}
		if length == len(input) {
			return string(input)
		}
	}
	var buf strings.Builder
	buf.Grow(length)

	if tr == nil {
		for i := 0; i < len(input); i++ {
			b := input[i]
			buf.WriteByte('%')
			buf.WriteByte(upperHex[b>>4])
			buf.WriteByte(upperHex[b&0x0f])
		}
		return buf.String()
	}

	for i := 0; i < len(input); i++ {
		b := input[i]
		if !tr.ByteShouldBeEncoded(b) {
			buf.WriteByte(b)
			continue
		}
		buf.WriteByte('%')
		buf.WriteByte(upperHex[b>>4])
		buf.WriteByte(upperHex[b&0x0f])
	}

	return buf.String()
}
