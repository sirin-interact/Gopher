package frame

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"testing"
)

func TestSplitComplete(t *testing.T) {
	enc := encoder(t)
	rnd := rand.New(rand.NewPCG(264, 41))
	var s Splitter
	defer s.Release()
	for _, th := range []int{-1, 0, 256, 32768} {
		var src []byte
		var want [][]byte
		for _, n := range []int{1, 126, 127, 128, 255, 256, 257, 4096, 4097, 16383, 16384, 65536, 10, 200000} {
			p := make([]byte, n)
			for i := range p {
				p[i] = byte(rnd.Uint32())
			}
			want = append(want, p)
			var err error
			src, err = enc.Append(src, p, th)
			if err != nil {
				t.Fatal(err)
			}
		}
		reader := NewReader(bytes.NewReader(src), MaxPacket)
		reader.SetCompression(th)
		for i, p := range want {
			before, err := reader.Next()
			if err != nil || !bytes.Equal(before, p) {
				t.Fatal("reader", i, err)
			}
			packet, next, err := s.Next(src, th)
			if err != nil || !bytes.Equal(before, packet) || len(next) >= len(src) {
				t.Fatal("split", th, i, err)
			}
			src = next
		}
		s.Release()
		if s.scratch != nil || cap(s.decoder.plain) > baseBuffer {
			t.Fatal("held a large batch")
		}
		if len(src) != 0 {
			t.Fatal("leftover bytes")
		}
	}
}

func TestSplitBoundaries(t *testing.T) {
	var s Splitter
	defer s.Release()
	for _, test := range []struct {
		src       []byte
		threshold int
		err       error
	}{
		{[]byte{0}, -1, ErrLength},
		{[]byte{128}, -1, io.ErrUnexpectedEOF},
		{[]byte{128, 128, 128, 0}, -1, ErrLength},
		{[]byte{1}, -1, io.ErrUnexpectedEOF},
		{[]byte{2, 1}, 0, io.ErrUnexpectedEOF},
		{[]byte{1, 0}, 256, ErrLength},
		{[]byte{2, 3, 0}, 256, ErrCompression},
		{[]byte{2, 255, 255}, 0, ErrCompression},
	} {
		if _, _, err := s.Next(test.src, test.threshold); !errors.Is(err, test.err) {
			t.Fatalf("%x: %v, want %v", test.src, err, test.err)
		}
	}
}
