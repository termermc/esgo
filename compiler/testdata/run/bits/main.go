package main

type Flags uint8

const (
	Bold Flags = 1 << iota
	Italic
	Code
)

type Color uint32

func mix(h uint32, b byte) uint32 { return (h ^ uint32(b)) * 16777619 }

func fnv(s string) uint32 {
	h := uint32(2166136261)
	for i := range len(s) {
		h = mix(h, s[i])
	}
	return h
}

func hash31(s string) int32 {
	var h int32
	for _, r := range s {
		h = h*31 + r
	}
	return h
}

type box struct {
	n uint16
	c [4]uint8
}

var table = [256]bool{'&': true, '<': true, 'a': true}

var small = [...]int{2: 5, 0: 1}

func isSpecial(c byte) bool { return table[c] }

func digit(c byte) bool { return c-'0' < 10 }

func hex(c byte) string { return "0123456789abcdef"[c>>4:c>>4+1] + "0123456789abcdef"[c&15:c&15+1] }

func fold(b []byte) {
	for i := range b {
		if 'A' <= b[i] && b[i] <= 'Z' {
			b[i] += 'a' - 'A'
		}
	}
}

func rot(x uint32, n uint) uint32 { return x<<n | x>>(32-n) }

func main() {
	f := Bold | Code
	println(f, f&Italic != 0, f&Code != 0, f&^Bold, ^f)
	f |= Italic
	f &^= Code
	f ^= Bold
	println(f)

	println(fnv("hello"), hash31("the quick brown fox jumps over"))
	a, b := uint8(200), uint8(100)
	println(a+b, a*b, b-a, a/b, a%b, -a)
	i8, j8 := int8(100), int8(100)
	println(i8+j8, i8*j8, -i8-j8, i8<<1, i8>>2, ^i8)
	i16 := int16(-32768)
	i16--
	println(i16, -int16(-32768+int16(b)*0))
	u16 := uint16(65535)
	u16++
	println(u16)
	u32 := uint32(4000000000)
	u32 += 500000000
	println(u32, u32*3, u32|1, ^u32, u32>>1, u32<<4, u32&0xffff0000)
	i32 := int32(2000000000)
	println(i32+i32, i32*3, i32<<1, -i32>>3)

	big := 300
	println(uint8(big), int8(big), uint16(-big), uint32(-big), int32(big), byte(big*7), int8(a), uint8(i8))
	fl := 300.7
	println(uint8(int(fl)), int(fl))

	x, y := 12, 10
	println(x&y, x|y, x^y, x&^y, x<<y, x>>1, -x>>1, ^x)
	n := 40
	println(uint32(1)<<n, uint32(5)>>n, int32(-5)>>n, -5>>n, uint8(1)<<(n-33), int32(1)<<n)
	var u uint = 5
	println(u&4, u|8, u<<3, u>>1)
	const custom uint64 = 1 << 32
	a64, b64 := custom|5, custom<<3|4
	println(a64&custom != 0, a64&b64, a64|b64, a64^b64, a64&^4, a64>>30, a64<<2, b64>>n)
	c64, d64 := int64(-5), int64(1)<<40
	println(c64&d64, c64|d64, c64^d64, c64&^d64, ^c64, c64>>1, c64>>60, d64>>3, c64<<33)
	println(rot(0x12345678, 8), rot(1, 0))

	e := box{n: 65535}
	e.n++
	e.c[1]--
	e.c[2] += 200
	e.c[2] += 200
	println(e.n, e.c[1], e.c[2])
	m := map[string]uint8{"a": 255}
	m["a"]++
	m["b"]--
	m["c"] |= 6
	println(m["a"], m["b"], m["c"])

	println(isSpecial('a'), isSpecial('b'), digit('7'), digit('x'), hex(0xaf))
	for _, s := range []string{"a", "7", "\u0130", "\u0161", "\u4e00"} {
		println(isSpecial(s[0]), digit(s[0]), s[0]|0x20 == 'a', s[0]&0x7f == 'a' && s[0] < 128)
	}
	bs := []byte("Hello É")
	fold(bs)
	println(string(bs), len(small), small[2], cap(make([]int, 3)) >= 3)

	buf := [8]byte{1, 2, 3}
	part := buf[1:3]
	println(len(part), part[1], len(buf[:]))
	list := []box{{n: 1}, {n: 2}}
	clear(list)
	nums := []int{1, 2}
	clear(nums)
	println(list[0].n, len(list), nums[1], copy(bs, "xyz"), string(bs[:4]))
}
