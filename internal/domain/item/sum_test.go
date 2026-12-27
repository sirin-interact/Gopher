package item

import (
	"encoding/binary"
	"hash/crc32"
	"strings"
	"testing"
	"unicode/utf16"
)

func plainHash(s string) uint32 {
	units := utf16.Encode([]rune(s))
	b := binary.LittleEndian.AppendUint32([]byte{tagString}, uint32(len(units)))
	for _, u := range units {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return crc32.Checksum(b, crc32.MakeTable(crc32.Castagnoli))
}

func FuzzHashString(f *testing.F) {
	for _, s := range []string{"", "a", "abcd", "abcdefghi", "가나다라마", "ab\U0001F600cd", "\xff\xf0\x80", strings.Repeat("x가", 50), "\xed\xa0\x80"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if got, want := hashString(s), plainHash(s); got != want {
			t.Errorf("%q: %08x, want %08x", s, got, want)
		}
	})
}

func TestNumberHashes(t *testing.T) {
	table := crc32.MakeTable(crc32.Castagnoli)
	const v = 0x0123456789ABCDEF
	b := binary.LittleEndian.AppendUint64([]byte{tagLong}, v)
	if got, want := hashLong(v), crc32.Checksum(b, table); got != want {
		t.Errorf("%08x, want %08x", got, want)
	}
}

func BenchmarkHashText(b *testing.B) {
	for name, s := range map[string]string{"ascii": strings.Repeat("a", 1024), "hangul": strings.Repeat("가", 1024)} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				hashString(s)
			}
		})
	}
}
