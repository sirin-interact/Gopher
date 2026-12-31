package text

import "unicode/utf16"

// Units counts the UTF-16 units of s, which is how the game measures texts. An invalid byte counts as one.
func Units(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
