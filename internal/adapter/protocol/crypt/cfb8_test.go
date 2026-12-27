package crypt

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
)

// simple follows the definition of CFB8 and is the reference for the fast paths.
type simple struct {
	block cipher.Block
	reg   []byte
}

func newSimple(key, iv []byte) *simple {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	return &simple{block, bytes.Clone(iv)}
}

func (s *simple) encrypt(b []byte) []byte {
	out, key := make([]byte, len(b)), make([]byte, 16)
	for i, c := range b {
		s.block.Encrypt(key, s.reg)
		out[i] = c ^ key[0]
		s.reg = append(s.reg[1:], out[i])
	}
	return out
}

func randomBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

func TestRandomSplits(t *testing.T) {
	forEachPath(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 2))
		for range 40 {
			key, iv := randomBytes(r, 16), randomBytes(r, 16)
			plain := randomBytes(r, 1+r.IntN(9000))
			want := newSimple(key, iv).encrypt(plain)
			enc, _ := NewEncrypter(key, iv)
			dec, _ := NewDecrypter(key, iv)
			got := bytes.Clone(plain)
			for rest := got; len(rest) > 0; {
				n := 1 + r.IntN(min(len(rest), 1+r.IntN(1200)))
				enc.XORKeyStream(rest[:n], rest[:n])
				rest = rest[n:]
			}
			if !bytes.Equal(got, want) {
				t.Fatal("cipher text differs")
			}
			for rest := got; len(rest) > 0; {
				n := 1 + r.IntN(min(len(rest), 1+r.IntN(1200)))
				dec.XORKeyStream(rest[:n], rest[:n])
				rest = rest[n:]
			}
			if !bytes.Equal(got, plain) {
				t.Fatal("plain text differs")
			}
		}
	})
}

func TestBatchMatchesSimpleCipher(t *testing.T) {
	forEachPath(t, func(t *testing.T) {
		const splits, connections = 10_000, 23
		r := rand.New(rand.NewPCG(3, 4))
		var streams []*CFB8
		var reference []*simple
		for range connections {
			key, iv := randomBytes(r, 16), randomBytes(r, 16)
			s, err := NewEncrypter(key, iv)
			if err != nil {
				t.Fatal(err)
			}
			streams, reference = append(streams, s), append(reference, newSimple(key, iv))
		}
		var b Batch
		for done := 0; done < splits; {
			order := r.Perm(connections)[:r.IntN(connections+1)]
			var part []*CFB8
			var bufs, want [][]byte
			for _, i := range order {
				n := r.IntN(100)
				if r.IntN(50) == 0 {
					n = r.IntN(3 * maxStep)
				}
				plain := randomBytes(r, n)
				part, bufs, want = append(part, streams[i]), append(bufs, plain), append(want, reference[i].encrypt(plain))
			}
			b.Encrypt(part, bufs)
			for i := range bufs {
				if !bytes.Equal(bufs[i], want[i]) {
					t.Fatalf("split %d of %d bytes differs", done+i, len(bufs[i]))
				}
			}
			done += len(order)
		}
		if slices.ContainsFunc(b.at[:], func(p *byte) bool { return p != nil }) || b.lane[0].stream != nil {
			t.Error("batch keeps references")
		}
	})
}

func TestKeySizes(t *testing.T) {
	for _, n := range []int{0, 15, 24, 32} {
		if _, err := NewEncrypter(make([]byte, n), make([]byte, 16)); err == nil {
			t.Errorf("key of %d bytes accepted", n)
		}
		if _, err := NewDecrypter(make([]byte, 16), make([]byte, n)); err == nil {
			t.Errorf("iv of %d bytes accepted", n)
		}
	}
}

func TestCipherAllocations(t *testing.T) {
	streams, bufs := lanesOf(t, 20, 600)
	dec, _ := NewDecrypter(make([]byte, 16), make([]byte, 16))
	b := new(Batch)
	if n := testing.AllocsPerRun(50, func() {
		b.Encrypt(streams, bufs)
		streams[0].XORKeyStream(bufs[0], bufs[0])
		dec.XORKeyStream(bufs[0], bufs[0])
	}); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func lanesOf(t testing.TB, n, size int) (streams []*CFB8, bufs [][]byte) {
	r := rand.New(rand.NewPCG(5, 6))
	for range n {
		s, err := NewEncrypter(randomBytes(r, 16), randomBytes(r, 16))
		if err != nil {
			t.Fatal(err)
		}
		streams, bufs = append(streams, s), append(bufs, randomBytes(r, size))
	}
	return streams, bufs
}

func BenchmarkCFB8(b *testing.B) {
	for name, make := range map[string]func(key, iv []byte) (*CFB8, error){"encrypt": NewEncrypter, "decrypt": NewDecrypter} {
		b.Run(name, func(b *testing.B) {
			c, _ := make([]byte("0123456789abcdef"), []byte("0123456789abcdef"))
			buf := bytes.Repeat([]byte("gopher"), 2000)
			b.SetBytes(int64(len(buf)))
			b.ReportAllocs()
			for b.Loop() {
				c.XORKeyStream(buf, buf)
			}
		})
	}
}

func BenchmarkBatch(b *testing.B) {
	for _, n := range []int{2, 3, 4, 8, 64} {
		for _, size := range []int{200, 12000} {
			b.Run(strconv.Itoa(n)+"x"+strconv.Itoa(size), func(b *testing.B) {
				streams, bufs := lanesOf(b, n, size)
				batch := new(Batch)
				b.SetBytes(int64(n * size))
				b.ReportAllocs()
				for b.Loop() {
					batch.Encrypt(streams, bufs)
				}
			})
		}
	}
}
