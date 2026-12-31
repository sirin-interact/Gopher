package text

import (
	"testing"
	"unicode/utf16"
)

func TestUnits(t *testing.T) {
	for _, s := range []string{"", "abc", "größe", "한국어", "a😀b", "\xff\xfe", "a\xf0\x9f\x98", "\u0000"} {
		if got, want := Units(s), len(utf16.Encode([]rune(s))); got != want {
			t.Errorf("%q has %d units, want %d", s, got, want)
		}
	}
}
