package classfile

import (
	"unicode/utf8"
)

// DecodeMUTF8 reads modified UTF-8, the encoding of the names of a class file. A lone surrogate stays a lone
// surrogate, in three bytes as WTF-8, so that a name that Java reads back is the same one.
func DecodeMUTF8(b []byte) (string, bool) {
	if plain(b) {
		return string(b), true
	}
	out := make([]byte, 0, len(b))
	for i := 0; i < len(b); {
		c := b[i]
		switch {
		case c < 0x80:
			out = append(out, c)
			i++
		case c&0xE0 == 0xC0:
			if i+1 >= len(b) || b[i+1]&0xC0 != 0x80 {
				return "", false
			}
			out = utf8.AppendRune(out, rune(c&0x1F)<<6|rune(b[i+1]&0x3F))
			i += 2
		case c&0xF0 == 0xE0:
			u, ok := unit3(b[i:])
			if !ok {
				return "", false
			}
			i += 3
			if u >= 0xD800 && u < 0xDC00 {
				if lo, ok := unit3(b[i:]); ok && lo >= 0xDC00 && lo < 0xE000 {
					out = utf8.AppendRune(out, 0x10000+(u-0xD800)<<10+(lo-0xDC00))
					i += 3
					continue
				}
			}
			out = appendUnit3(out, u)
		default:
			return "", false
		}
	}
	return string(out), true
}

// plain reports whether b is one byte per character and no NUL, which most names are.
func plain(b []byte) bool {
	for _, c := range b {
		if c == 0 || c >= 0x80 {
			return false
		}
	}
	return true
}

func unit3(b []byte) (rune, bool) {
	if len(b) < 3 || b[0]&0xF0 != 0xE0 || b[1]&0xC0 != 0x80 || b[2]&0xC0 != 0x80 {
		return 0, false
	}
	return rune(b[0]&0x0F)<<12 | rune(b[1]&0x3F)<<6 | rune(b[2]&0x3F), true
}

// appendUnit3 also writes surrogates, which keeps an unpaired one intact.
func appendUnit3(b []byte, u rune) []byte {
	if u < 0x800 {
		return utf8.AppendRune(b, u)
	}
	return append(b, 0xE0|byte(u>>12), 0x80|byte(u>>6)&0x3F, 0x80|byte(u)&0x3F)
}

// EncodeMUTF8 writes s in modified UTF-8, the exact inverse of DecodeMUTF8. NUL becomes two bytes, and a
// character outside the basic plane becomes a surrogate pair.
func EncodeMUTF8(s string) []byte {
	if plain([]byte(s)) {
		return []byte(s)
	}
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); {
		c := s[i]
		if c != 0 && c < 0x80 {
			out = append(out, c)
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case c == 0:
			out = append(out, 0xC0, 0x80)
		case r >= 0x10000:
			r -= 0x10000
			out = appendUnit3(out, 0xD800+r>>10)
			out = appendUnit3(out, 0xDC00+r&0x3FF)
		default:
			out = append(out, s[i:i+size]...)
		}
		i += size
	}
	return out
}

// UTF16 splits s into UTF-16 units. A lone surrogate, which has three bytes in s, stays one.
func UTF16(s string) []uint16 {
	out := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		if c := s[i]; c < 0x80 {
			out = append(out, uint16(c))
			i++
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if size == 1 && s[i] == 0xED {
			if u, ok := unit3([]byte(s[i:min(i+3, len(s))])); ok {
				r, size = u, 3
			}
		}
		if r >= 0x10000 {
			r -= 0x10000
			out = append(out, uint16(0xD800+r>>10), uint16(0xDC00+r&0x3FF))
		} else {
			out = append(out, uint16(r))
		}
		i += size
	}
	return out
}

// FromUTF16 joins UTF-16 units into a string, keeping a lone surrogate as it is.
func FromUTF16(u []uint16) string {
	out := make([]byte, 0, 2*len(u))
	for i := 0; i < len(u); {
		v := rune(u[i])
		if v >= 0xD800 && v < 0xDC00 && i+1 < len(u) && rune(u[i+1]) >= 0xDC00 && rune(u[i+1]) < 0xE000 {
			out = utf8.AppendRune(out, 0x10000+(v-0xD800)<<10+(rune(u[i+1])-0xDC00))
			i += 2
			continue
		}
		out = appendUnit3(out, v)
		i++
	}
	return string(out)
}
