package crypt

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"math/rand/v2"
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

func (s *simple) decrypt(b []byte) []byte {
	out, key := make([]byte, len(b)), make([]byte, 16)
	for i, c := range b {
		s.block.Encrypt(key, s.reg)
		out[i] = c ^ key[0]
		s.reg = append(s.reg[1:], c)
	}
	return out
}

func forEachPath(t *testing.T, f func(*testing.T)) {
	onEachPath(func(name string) { t.Run(name, f) })
}

func randomBytes(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

// padded returns n bytes between others, and tells later whether those others are still what they were.
func padded(r *rand.Rand, n int) (b []byte, intact func() bool) {
	const pad = 80
	all := randomBytes(r, n+2*pad)
	was := bytes.Clone(all)
	return all[pad : pad+n : pad+n], func() bool {
		return bytes.Equal(all[:pad], was[:pad]) && bytes.Equal(all[pad+n:], was[pad+n:])
	}
}

func mustDecode(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The examples F.3.7 and F.3.8 of NIST SP 800-38A.
func TestKnownAnswer(t *testing.T) {
	key, iv := mustDecode(t, "2b7e151628aed2a6abf7158809cf4f3c"), mustDecode(t, "000102030405060708090a0b0c0d0e0f")
	plain, secret := mustDecode(t, "6bc1bee22e409f96e93d7e117393172aae2d"), mustDecode(t, "3b79424c9c0dd436bace9e0ed4586a4f32b9")
	forEachPath(t, func(t *testing.T) {
		enc, _ := NewEncrypter(key, iv)
		dec, _ := NewDecrypter(key, iv)
		got := make([]byte, len(plain))
		if enc.XORKeyStream(got, plain); !bytes.Equal(got, secret) {
			t.Errorf("encrypted to %x", got)
		}
		if dec.XORKeyStream(got, secret); !bytes.Equal(got, plain) {
			t.Errorf("decrypted to %x", got)
		}
		for _, n := range []int{2, 3, 8, 9, 16, 21} {
			var streams []*CFB8
			var dst, src [][]byte
			for range n {
				s, _ := NewEncrypter(key, iv)
				streams, dst, src = append(streams, s), append(dst, make([]byte, len(plain))), append(src, plain)
			}
			new(Batch).Encrypt(streams, dst, src)
			for i := range dst {
				if !bytes.Equal(dst[i], secret) {
					t.Errorf("stream %d of %d encrypted to %x", i, n, dst[i])
				}
			}
		}
	})
}

func TestRandomSplits(t *testing.T) {
	forEachPath(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 2))
		for round := range 80 {
			key, iv := randomBytes(r, 16), randomBytes(r, 16)
			plain := randomBytes(r, 1+r.IntN(9000)<<(round%3))
			secret := newSimple(key, iv).encrypt(plain)
			if back := newSimple(key, iv).decrypt(secret); !bytes.Equal(back, plain) {
				t.Fatal("the reference does not decrypt what it encrypts")
			}
			enc, _ := NewEncrypter(key, iv)
			dec, _ := NewDecrypter(key, iv)
			for _, way := range []struct {
				name     string
				c        *CFB8
				in, want []byte
			}{{"cipher", enc, plain, secret}, {"plain", dec, secret, plain}} {
				src, srcIntact := padded(r, len(plain))
				copy(src, way.in)
				dst, dstIntact := src, srcIntact
				if round%2 == 1 {
					dst, dstIntact = padded(r, len(plain))
				}
				for at := 0; at < len(src); {
					n := 1 + r.IntN(min(len(src)-at, 1+r.IntN(1200)))
					if r.IntN(8) == 0 {
						n = len(src) - at
					}
					way.c.XORKeyStream(dst[at:at+n], src[at:at+n])
					at += n
				}
				if !bytes.Equal(dst, way.want) {
					t.Fatalf("round %d: %s text of %d bytes differs", round, way.name, len(plain))
				}
				if round%2 == 1 && !bytes.Equal(src, way.in) {
					t.Fatalf("round %d: the source changed", round)
				}
				if !srcIntact() || !dstIntact() {
					t.Fatalf("round %d: bytes outside the %s text changed", round, way.name)
				}
			}
		}
	})
}

// Every length takes its own way through the blocks, also with a register that is not the first one.
func TestEveryLength(t *testing.T) {
	forEachPath(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(7, 8))
		key, iv := randomBytes(r, 16), randomBytes(r, 16)
		lengths := []int{maxStep - 1, maxStep, maxStep + 1, maxStep + 15, maxStep + 16, maxStep + 17, 2*maxStep + 31, 3*maxStep + 40}
		for n := range 300 {
			lengths = append(lengths, n)
		}
		for _, n := range lengths {
			for _, before := range []int{0, 1, 15, 16, 37} {
				for _, inPlace := range []bool{true, false} {
					start, plain := randomBytes(r, before), randomBytes(r, n)
					reference := newSimple(key, iv)
					reference.encrypt(start)
					secret := reference.encrypt(plain)
					enc, _ := NewEncrypter(key, iv)
					dec, _ := NewDecrypter(key, iv)
					enc.XORKeyStream(start, start)
					dec.XORKeyStream(start, start)
					for _, way := range []struct {
						c        *CFB8
						in, want []byte
					}{{enc, plain, secret}, {dec, secret, plain}} {
						src, srcIntact := padded(r, n)
						copy(src, way.in)
						dst, dstIntact := src, srcIntact
						if !inPlace {
							dst, dstIntact = padded(r, n)
						}
						way.c.XORKeyStream(dst, src)
						if !bytes.Equal(dst, way.want) || !srcIntact() || !dstIntact() {
							t.Fatalf("%d bytes after %d, in place %v, decrypting %v", n, before, inPlace, way.c.decrypt)
						}
					}
					// what follows shows whether the registers are right
					tail := randomBytes(r, 40)
					secret = reference.encrypt(tail)
					got := bytes.Clone(tail)
					if enc.XORKeyStream(got, got); !bytes.Equal(got, secret) {
						t.Fatalf("after %d bytes the stream encrypts wrongly", n)
					}
					if dec.XORKeyStream(got, got); !bytes.Equal(got, tail) {
						t.Fatalf("after %d bytes the stream decrypts wrongly", n)
					}
				}
			}
		}
	})
}

// A read or a write past the buffers would hit a page that nobody may touch.
func TestEdgesOfMemory(t *testing.T) {
	const pages = 3
	one, two := fenced(t, pages), fenced(t, pages)
	clear(one)
	clear(two)
	places := []struct {
		name     string
		src, dst func(n int) []byte
	}{
		{"in place at the end", func(n int) []byte { return one[len(one)-n:] }, nil},
		{"in place at the start", func(n int) []byte { return one[:n] }, nil},
		{"both at the end", func(n int) []byte { return one[len(one)-n:] }, func(n int) []byte { return two[len(two)-n:] }},
		{"both at the start", func(n int) []byte { return one[:n] }, func(n int) []byte { return two[:n] }},
		{"from the end to the start", func(n int) []byte { return one[len(one)-n:] }, func(n int) []byte { return two[:n] }},
		{"from the start to the end", func(n int) []byte { return one[:n] }, func(n int) []byte { return two[len(two)-n:] }},
	}
	lengths := []int{maxStep - 1, maxStep, maxStep + 1, maxStep + 17, 2*maxStep + 5, len(one)}
	for n := 1; n <= 130; n++ {
		lengths = append(lengths, n)
	}
	forEachPath(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(9, 10))
		key, iv := randomBytes(r, 16), randomBytes(r, 16)
		for _, n := range lengths {
			plain := randomBytes(r, n)
			secret := newSimple(key, iv).encrypt(plain)
			for _, p := range places {
				enc, _ := NewEncrypter(key, iv)
				dec, _ := NewDecrypter(key, iv)
				for _, way := range []struct {
					c        *CFB8
					in, want []byte
				}{{enc, plain, secret}, {dec, secret, plain}} {
					src := p.src(n)
					dst := src
					if p.dst != nil {
						dst = p.dst(n)
					}
					copy(src, way.in)
					way.c.XORKeyStream(dst, src)
					if !bytes.Equal(dst, way.want) {
						t.Fatalf("%d bytes %s, decrypting %v", n, p.name, way.c.decrypt)
					}
				}
			}
		}
	})
}

func TestBatchAtEdgesOfMemory(t *testing.T) {
	const most, pages = 21, 3
	var one, two [most][]byte
	for i := range most {
		one[i], two[i] = fenced(t, pages), fenced(t, pages)
		clear(one[i])
		clear(two[i])
	}
	forEachPath(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(11, 12))
		var b Batch
		for round := range 300 {
			var streams []*CFB8
			var dst, src, want [][]byte
			for i := range 1 + r.IntN(most) {
				key, iv := randomBytes(r, 16), randomBytes(r, 16)
				n := r.IntN(70)
				switch r.IntN(6) {
				case 0:
					n = r.IntN(len(one[i]) + 1)
				case 1:
					n = 16 * r.IntN(40)
				}
				plain := randomBytes(r, n)
				from, to := one[i][len(one[i])-n:], two[i][len(two[i])-n:]
				if (round+i)%2 == 1 {
					from = one[i][:n]
				}
				switch (round + i) % 3 {
				case 1:
					to = two[i][:n]
				case 2:
					to = from
				}
				copy(from, plain)
				s, _ := NewEncrypter(key, iv)
				streams, dst, src = append(streams, s), append(dst, to), append(src, from)
				want = append(want, newSimple(key, iv).encrypt(plain))
			}
			b.Encrypt(streams, dst, src)
			for i := range dst {
				if !bytes.Equal(dst[i], want[i]) {
					t.Fatalf("round %d: stream %d of %d with %d bytes differs", round, i, len(dst), len(dst[i]))
				}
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
			var dst, src, plain, want [][]byte
			var inPlace []bool
			var intact []func() bool
			for _, i := range order {
				n := r.IntN(100)
				switch r.IntN(50) {
				case 0:
					n = r.IntN(3 * maxStep)
				case 1, 2, 3, 4, 5:
					n = r.IntN(1500)
				case 6, 7:
					n = 16 * r.IntN(20)
				}
				from, fromIntact := padded(r, n)
				to, toIntact, same := from, fromIntact, true
				if r.IntN(2) == 0 {
					to, toIntact = padded(r, n)
					same = false
				}
				part, dst, src, plain = append(part, streams[i]), append(dst, to), append(src, from), append(plain, bytes.Clone(from))
				want, inPlace, intact = append(want, reference[i].encrypt(from)), append(inPlace, same), append(intact, fromIntact, toIntact)
			}
			b.Encrypt(part, dst, src)
			for i := range dst {
				if !bytes.Equal(dst[i], want[i]) {
					t.Fatalf("split %d of %d bytes differs", done+i, len(dst[i]))
				}
				if !inPlace[i] && !bytes.Equal(src[i], plain[i]) {
					t.Fatalf("the source of split %d changed", done+i)
				}
				if !intact[2*i]() || !intact[2*i+1]() {
					t.Fatalf("bytes outside split %d of %d bytes changed", done+i, len(dst[i]))
				}
			}
			done += len(order)
			if i := r.IntN(connections); r.IntN(3) == 0 { // a stream is also used alone in between
				alone := randomBytes(r, r.IntN(300))
				secret := reference[i].encrypt(alone)
				if streams[i].XORKeyStream(alone, alone); !bytes.Equal(alone, secret) {
					t.Fatalf("stream %d alone differs after split %d", i, done)
				}
			}
		}
		for i := range b.lane {
			if l := &b.lane[i]; l.stream != nil || l.dst != nil || l.src != nil || b.from[i] != nil || b.to[i] != nil {
				t.Fatalf("lane %d keeps references", i)
			}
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
	forEachPath(t, func(t *testing.T) {
		streams, bufs := lanesOf(t, 20, 600)
		_, other := lanesOf(t, 20, 600)
		dec, _ := NewDecrypter(make([]byte, 16), make([]byte, 16))
		b := new(Batch)
		if n := testing.AllocsPerRun(50, func() {
			b.Encrypt(streams, bufs, bufs)
			b.Encrypt(streams, other, bufs)
			streams[0].XORKeyStream(bufs[0], bufs[0])
			dec.XORKeyStream(bufs[0], bufs[0])
			dec.XORKeyStream(other[0][:77], bufs[0][:77])
		}); n != 0 {
			t.Errorf("%v allocations", n)
		}
	})
}

func FuzzAgainstSimpleCipher(f *testing.F) {
	f.Add([]byte("0123456789abcdef0123456789abcdef and a text that is longer than one block of AES"), uint64(0x9e3779b97f4a7c15))
	f.Add(bytes.Repeat([]byte{7, 200, 31}, 700), uint64(1<<40+5))
	f.Add(make([]byte, 49), uint64(0))
	f.Fuzz(func(t *testing.T, data []byte, cuts uint64) {
		if len(data) < 32 {
			return
		}
		key, iv, plain := data[:16], data[16:32], data[32:]
		secret := newSimple(key, iv).encrypt(plain)
		onEachPath(func(path string) {
			r := rand.New(rand.NewPCG(cuts, 1))
			enc, _ := NewEncrypter(key, iv)
			dec, _ := NewDecrypter(key, iv)
			got, back := make([]byte, len(plain)), bytes.Clone(secret)
			for at := 0; at < len(plain); {
				n := 1 + r.IntN(min(len(plain)-at, 1+r.IntN(100)))
				enc.XORKeyStream(got[at:at+n], plain[at:at+n])
				at += n
			}
			for at := 0; at < len(plain); {
				n := 1 + r.IntN(min(len(plain)-at, 1+r.IntN(100)))
				dec.XORKeyStream(back[at:at+n], back[at:at+n])
				at += n
			}
			if !bytes.Equal(got, secret) || !bytes.Equal(back, plain) {
				t.Fatalf("%s: a stream of %d bytes differs", path, len(plain))
			}

			// the same bytes as several streams with keys of their own
			var streams []*CFB8
			var reference []*simple
			var dst, src, want [][]byte
			for rest, i := plain, 0; len(rest) > 0; i++ {
				n := min(len(rest), r.IntN(2+len(plain)/(1+r.IntN(24))))
				own := bytes.Clone(key)
				own[i%16] ^= byte(1 + i/16)
				s, _ := NewEncrypter(own, iv)
				streams, reference = append(streams, s), append(reference, newSimple(own, iv))
				from := bytes.Clone(rest[:n])
				to := from
				if r.IntN(2) == 0 {
					to = make([]byte, n)
				}
				dst, src, want = append(dst, to), append(src, from), append(want, reference[i].encrypt(from))
				rest = rest[n:]
			}
			var b Batch
			b.Encrypt(streams, dst, src)
			for i := range dst {
				if !bytes.Equal(dst[i], want[i]) {
					t.Fatalf("%s: stream %d of %d with %d bytes differs", path, i, len(dst), len(dst[i]))
				}
				more := []byte("what follows shows the register")
				secret := reference[i].encrypt(more)
				if streams[i].XORKeyStream(more, more); !bytes.Equal(more, secret) {
					t.Fatalf("%s: stream %d of %d goes on wrongly after %d bytes", path, i, len(dst), len(dst[i]))
				}
			}
		})
	})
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
	makers := map[string]func(key, iv []byte) (*CFB8, error){"encrypt": NewEncrypter, "decrypt": NewDecrypter}
	for _, name := range []string{"encrypt", "decrypt"} {
		for _, size := range []int{24, 300, 12000} {
			b.Run(name+"/"+strconv.Itoa(size), func(b *testing.B) {
				c, _ := makers[name]([]byte("0123456789abcdef"), []byte("0123456789abcdef"))
				buf := bytes.Repeat([]byte("gopher"), size/6)
				b.SetBytes(int64(len(buf)))
				b.ReportAllocs()
				for b.Loop() {
					c.XORKeyStream(buf, buf)
				}
			})
		}
	}
}

func BenchmarkBatch(b *testing.B) {
	for _, n := range []int{2, 3, 4, 8, 16, 64} {
		for _, size := range []int{200, 1500, 12000} {
			b.Run(strconv.Itoa(n)+"x"+strconv.Itoa(size), func(b *testing.B) {
				streams, bufs := lanesOf(b, n, size)
				batch := new(Batch)
				b.SetBytes(int64(n * size))
				b.ReportAllocs()
				for b.Loop() {
					batch.Encrypt(streams, bufs, bufs)
				}
			})
		}
	}
}

// Ticks differ: most players get little, some a lot.
func BenchmarkUnevenBatch(b *testing.B) {
	for _, n := range []int{5, 16, 64} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			streams, bufs := lanesOf(b, n, 9000)
			r := rand.New(rand.NewPCG(13, 14))
			total := 0
			for i := range bufs {
				if i%8 != 0 {
					bufs[i] = bufs[i][:40+r.IntN(1200)]
				}
				total += len(bufs[i])
			}
			batch := new(Batch)
			b.SetBytes(int64(total))
			b.ReportAllocs()
			for b.Loop() {
				batch.Encrypt(streams, bufs, bufs)
			}
		})
	}
}
