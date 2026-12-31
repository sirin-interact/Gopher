package nbt

import (
	"slices"
	"unicode/utf8"
)

func isPlain(b []byte) bool {
	for _, c := range b {
		if c == 0 || c >= 0x80 {
			return false
		}
	}
	return true
}

// units counts the UTF-16 units of well-formed modified UTF-8.
func units(b []byte) int {
	n := 0
	for _, c := range b {
		if c&0xC0 != 0x80 {
			n++
		}
	}
	return n
}

func decodeMUTF8(b []byte) (string, error) {
	if isPlain(b) {
		return string(b), nil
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
				return "", ErrString
			}
			out = utf8.AppendRune(out, rune(c&0x1F)<<6|rune(b[i+1]&0x3F))
			i += 2
		case c&0xF0 == 0xE0:
			u, ok := unit3(b[i:])
			if !ok {
				return "", ErrString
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
			return "", ErrString
		}
	}
	return string(out), nil
}

func unit3(b []byte) (rune, bool) {
	if len(b) < 3 || b[0]&0xF0 != 0xE0 || b[1]&0xC0 != 0x80 || b[2]&0xC0 != 0x80 {
		return 0, false
	}
	return rune(b[0]&0x0F)<<12 | rune(b[1]&0x3F)<<6 | rune(b[2]&0x3F), true
}

// appendUnit3 also accepts surrogates, which keeps unpaired ones intact.
func appendUnit3(b []byte, u rune) []byte {
	if u < 0x800 {
		return utf8.AppendRune(b, u)
	}
	return append(b, 0xE0|byte(u>>12), 0x80|byte(u>>6)&0x3F, 0x80|byte(u)&0x3F)
}

// appendPlain appends the start of a text up to the first character that is different in modified UTF-8. Most texts have none.
func appendPlain(b []byte, s string) []byte {
	n := len(b)
	b = slices.Grow(b, len(s))[:n+len(s)]
	to := b[n:]
	for i := range to {
		if s[i]-1 >= 0x7F { // also for 0
			return b[:n+i]
		}
		to[i] = s[i]
	}
	return b
}

func appendMUTF8(b []byte, s string, limit int) []byte {
	start := len(b)
	b = appendPlain(b, s[:min(len(s), limit)])
	for i := len(b) - start; i < len(s); {
		c := s[i]
		if c != 0 && c < 0x80 {
			if len(b)-start+1 > limit {
				return b
			}
			b = append(b, c)
			i++
			continue
		}
		before := len(b)
		size := 1
		switch {
		case c == 0:
			b = append(b, 0xC0, 0x80)
		default:
			var r rune
			r, size = utf8.DecodeRuneInString(s[i:])
			switch {
			case r == utf8.RuneError && size == 1:
				if i+3 <= len(s) {
					if u, ok := unit3([]byte(s[i : i+3])); ok && u >= 0xD800 && u < 0xE000 {
						b = append(b, s[i:i+3]...)
						size = 3
						break
					}
				}
				b = append(b, 0xEF, 0xBF, 0xBD)
			case r >= 0x10000:
				r -= 0x10000
				b = appendUnit3(b, 0xD800+r>>10)
				b = appendUnit3(b, 0xDC00+r&0x3FF)
			default:
				b = append(b, s[i:i+size]...)
			}
		}
		if len(b)-start > limit {
			return b[:before]
		}
		i += size
	}
	return b
}
