package frame

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"math/rand/v2"
	"testing"
	"testing/iotest"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
)

func encoder(t testing.TB) *Encoder {
	t.Helper()
	e, err := NewEncoder(6)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestVectors(t *testing.T) {
	packet := []byte{4, 0, 0, 0, 0, 0, 0, 0, 1}
	for threshold, want := range map[int]string{-1: "09040000000000000001", 256: "0a00040000000000000001"} {
		got, err := encoder(t).Append(nil, packet, threshold)
		if err != nil || hex.EncodeToString(got) != want {
			t.Errorf("threshold %d: %x, %v", threshold, got, err)
		}
	}
	in, _ := hex.DecodeString("18a703789c1359c29c9e5f90915aa4304a0d620a00e92d9f68")
	r := NewReader(bytes.NewReader(in), MaxPacket)
	r.SetCompression(256)
	got, err := r.Next()
	want := append([]byte{0x14, 0xa4, 0x03}, bytes.Repeat([]byte("gopher "), 60)...)
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%q, %v", got, err)
	}
}

func TestStream(t *testing.T) {
	rnd := rand.New(rand.NewPCG(1, 2))
	key, iv := bytes.Repeat([]byte{3}, 16), bytes.Repeat([]byte{5}, 16)
	for _, sizes := range [][]int{{1, 255, 256, 257, 5000, 3, 200000, 9}, {baseBuffer, baseBuffer - 2, 2 * baseBuffer, 1}} {
		enc, _ := crypt.NewEncrypter(key, iv)
		e := encoder(t)
		var stream []byte
		var packets [][]byte
		const switchAt = 3
		for i, n := range sizes {
			p := make([]byte, n)
			for j := range p {
				p[j] = byte(rnd.IntN(16))
			}
			packets = append(packets, p)
			threshold := -1
			if i >= switchAt {
				threshold = 256
			}
			start := len(stream)
			var err error
			if stream, err = e.Append(stream, p, threshold); err != nil {
				t.Fatal(err)
			}
			if i >= switchAt {
				enc.XORKeyStream(stream[start:], stream[start:])
			}
		}
		for name, src := range map[string]io.Reader{
			"whole":    bytes.NewReader(stream),
			"one byte": iotest.OneByteReader(bytes.NewReader(stream)),
			"half":     iotest.HalfReader(bytes.NewReader(stream)),
			"data err": iotest.DataErrReader(bytes.NewReader(stream)),
		} {
			r := NewReader(src, MaxPacket)
			for i, want := range packets {
				if i == switchAt {
					dec, _ := crypt.NewDecrypter(key, iv)
					r.SetDecrypter(dec)
					r.SetCompression(256)
				}
				got, err := r.Next()
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("%s: packet %d: %d bytes, %v", name, i, len(got), err)
				}
			}
			if _, err := r.Next(); err != io.EOF {
				t.Fatalf("%s: end gave %v", name, err)
			}
			if len(r.buf) > 4*baseBuffer && r.pos == r.end {
				if r.fill(1); len(r.buf) != baseBuffer {
					t.Errorf("%s: buffer kept at %d", name, len(r.buf))
				}
			}
		}
	}
}

func TestBufferedReadsCanReturnToTheSocket(t *testing.T) {
	key := bytes.Repeat([]byte{4}, 16)
	e := encoder(t)
	for _, threshold := range []int{-1, 256} {
		enc, _ := crypt.NewEncrypter(key, key)
		packets := [][]byte{{1}, bytes.Repeat([]byte("second"), 30), bytes.Repeat([]byte("third"), 5000), {4}}
		var stream []byte
		for _, b := range packets {
			var err error
			if stream, err = e.Append(stream, b, threshold); err != nil {
				t.Fatal(err)
			}
		}
		enc.XORKeyStream(stream, stream)
		for _, split := range []int{1, 2, 3, 4, 17, 101, len(stream) - 1, len(stream)} {
			r := NewReader(bytes.NewReader(stream[split:]), MaxPacket)
			dec, _ := crypt.NewDecrypter(key, key)
			r.SetCompression(threshold)
			r.SetDecrypter(dec)
			got := 0
			for rest := stream[:split]; len(rest) != 0; {
				n := min(len(rest), 37)
				b := bytes.Clone(rest[:n])
				rest = rest[n:]
				if err := r.Feed(b); err != nil {
					t.Fatal(err)
				}
				clear(b) // the kernel reuses this buffer at once
				for {
					packet, err := r.Buffered()
					if err != nil {
						t.Fatal(err)
					}
					if packet == nil {
						break
					}
					if got >= len(packets) || !bytes.Equal(packet, packets[got]) {
						t.Fatalf("buffered packet %d at split %d", got, split)
					}
					got++
				}
			}
			for i, want := range packets[got:] {
				if packet, err := r.Next(); err != nil || !bytes.Equal(packet, want) {
					t.Fatalf("socket packet %d at split %d: %v", i+got, split, err)
				}
			}
		}
	}
}

func TestBufferedLimits(t *testing.T) {
	for _, b := range [][]byte{{0}, {128, 128, 128}, {5}} {
		r := NewReader(nil, 4)
		if err := r.Feed(b); err != nil {
			t.Fatal(err)
		}
		if _, err := r.Buffered(); err != ErrLength {
			t.Fatalf("%x gave %v", b, err)
		}
	}
	if err := NewReader(nil, MaxPacket).Feed(make([]byte, MaxFrame+baseBuffer+4)); err != ErrLength {
		t.Fatalf("bounded read-ahead gave %v", err)
	}
}

func TestHostileInput(t *testing.T) {
	bomb, _ := encoder(t).Append(nil, make([]byte, 1<<20), 256)
	for name, c := range map[string]struct {
		in        []byte
		threshold int
		want      error
	}{
		"zero length":      {[]byte{0}, -1, ErrLength},
		"long varint":      {[]byte{255, 255, 255, 1}, -1, ErrLength},
		"truncated length": {[]byte{255}, -1, io.ErrUnexpectedEOF},
		"truncated body":   {[]byte{5, 1}, -1, io.ErrUnexpectedEOF},
		"below threshold":  {[]byte{3, 10, 1, 2}, 256, ErrCompression},
		"garbage deflate":  {[]byte{5, 128, 4, 1, 2, 3}, 256, ErrCompression},
		"empty packet":     {[]byte{1, 0}, 256, ErrLength},
		"over limit":       {bomb, 256, ErrCompression},
		"frame over limit": {[]byte{0x81, 0x80, 4, 1}, -1, ErrLength},
	} {
		r := NewReader(bytes.NewReader(c.in), 64<<10)
		r.SetCompression(c.threshold)
		if _, err := r.Next(); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	lie, _ := encoder(t).Append(nil, make([]byte, 1000), 256)
	lie[1]--
	r := NewReader(bytes.NewReader(lie), MaxPacket)
	r.SetCompression(256)
	if _, err := r.Next(); !errors.Is(err, ErrCompression) {
		t.Errorf("wrong declared size: %v", err)
	}
}

func TestMemoryFollowsData(t *testing.T) {
	r := NewReader(bytes.NewReader([]byte{0xFF, 0xFF, 0x7F, 1}), MaxPacket)
	if _, err := r.Next(); err != io.ErrUnexpectedEOF || len(r.buf) != baseBuffer {
		t.Errorf("buffer of %d bytes, %v", len(r.buf), err)
	}
}

func FuzzReader(f *testing.F) {
	small, _ := encoder(f).Append(nil, []byte("hello"), 4)
	f.Add(small, true)
	f.Add([]byte{3, 1, 2, 3}, false)
	f.Fuzz(func(t *testing.T, b []byte, compressed bool) {
		r := NewReader(bytes.NewReader(b), 1<<16)
		if compressed {
			r.SetCompression(4)
		}
		for {
			p, err := r.Next()
			if err != nil {
				return
			}
			if len(p) == 0 {
				t.Fatal("empty packet")
			}
		}
	})
}

func BenchmarkEncodeSmall(b *testing.B) {
	e := encoder(b)
	p := make([]byte, 40)
	buf := make([]byte, 0, 64)
	b.ReportAllocs()
	for b.Loop() {
		buf, _ = e.Append(buf[:0], p, 256)
	}
}

func BenchmarkReadSmall(b *testing.B) {
	one, _ := encoder(b).Append(nil, make([]byte, 40), 256)
	src := bytes.NewReader(bytes.Repeat(one, 1000))
	r := NewReader(src, MaxPacket)
	r.SetCompression(256)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := r.Next(); err != nil {
			src.Seek(0, io.SeekStart)
		}
	}
}
