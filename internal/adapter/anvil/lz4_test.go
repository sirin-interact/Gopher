package anvil

import (
	"bytes"
	"encoding/hex"
	"math/rand/v2"
	"testing"
)

// The vectors come from LZ4BlockOutputStream and XXHash32 of lz4-java.
func TestLZ4VectorsOfJava(t *testing.T) {
	for want, stream := range map[string]string{
		"minecraft:stone minecraft:stone minecraft:granite minecraft:stone minecraft:stone minecraft:granite 12345": "4c5a34426c6f636b262b00000069000000ff760407ff016d696e6563726166743a73746f6e65201000076f6772616e69742200090c42000432005031323334354c5a34426c6f636b16000000000000000000000000",
		"short": "4c5a34426c6f636b160500000005000000bae0750b73686f72744c5a34426c6f636b16000000000000000000000000",
	} {
		b, err := hex.DecodeString(stream)
		must(t, err)
		got, err := readLZ4(nil, b)
		if err != nil || string(got) != want {
			t.Errorf("%q, %v", got, err)
		}
	}
	for n, want := range map[int]uint32{0: 0x8D3B42D8, 1: 0xBA2ACFB9, 15: 0x466D9E76, 16: 0xBD65B1D1, 37: 0x93FF89FA} {
		b := make([]byte, n)
		for i := range b {
			b[i] = byte(i * 7)
		}
		if got := xxh32(b, lz4Seed); got != want {
			t.Errorf("hash of %d bytes is %x, want %x", n, got, want)
		}
	}
}

func samples() (out [][]byte) {
	rng := rand.New(rand.NewPCG(5, 6))
	for _, n := range []int{0, 1, 12, 13, 17, 300, 4096, lz4Block - 1, lz4Block, lz4Block + 1, 3*lz4Block + 77} {
		noise, runs, text := make([]byte, n), make([]byte, n), make([]byte, n)
		for i := range noise {
			noise[i] = byte(rng.Uint32())
			runs[i] = byte(i / 700)
			text[i] = "minecraft:stone {level: 0}"[(i*i/50)%26]
		}
		out = append(out, noise, runs, text)
	}
	return out
}

func TestCompressionsRoundTrip(t *testing.T) {
	for i, raw := range samples() {
		for _, c := range []Compression{Deflate, None, LZ4} {
			packed := c.compress([]byte("head"), raw)
			var buf []byte
			got, err := c.decompress(packed[4:], &buf)
			if err != nil || !bytes.Equal(got, raw) || string(packed[:4]) != "head" {
				t.Errorf("compression %d of sample %d, %d bytes: %v", c, i, len(raw), err)
			}
		}
	}
}

func FuzzLZ4(f *testing.F) {
	for _, raw := range samples()[:12] {
		f.Add(appendLZ4(nil, raw))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, err := readLZ4(nil, b); err != nil {
			got, err := readLZ4(nil, appendLZ4(nil, b))
			if err != nil || !bytes.Equal(got, b) {
				t.Fatalf("%d bytes do not come back: %v", len(b), err)
			}
		}
	})
}
