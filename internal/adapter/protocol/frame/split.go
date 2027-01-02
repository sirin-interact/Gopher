package frame

import (
	"io"

	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Splitter walks complete frames already resident in memory. It is not for
// TCP reads. In particular, a partial frame at the end is always an error.
type Splitter struct {
	decoder Reader
	scratch *buf.Frame
}

func (s *Splitter) borrow(n int) []byte {
	s.Release()
	s.scratch = buf.Get(n)
	return s.scratch.B[:n]
}

// Release returns the borrowed scratch buffer after the final consumer has
// finished with it. The same splitter may be used again for another batch.
func (s *Splitter) Release() {
	if s.scratch != nil {
		s.decoder.plain = nil
		s.scratch.Release()
		s.scratch = nil
	}
}

// Next borrows b for an uncompressed packet. Consume packet before the next
// call and before releasing b. The caller owns the lifetime of rest.
func (s *Splitter) Next(b []byte, threshold int) (packet, rest []byte, err error) {
	body, rest, err := Cut(b)
	if err != nil {
		return nil, nil, err
	}
	packet, err = s.Decode(body, threshold)
	if err != nil {
		return nil, nil, err
	}
	return packet, rest, nil
}

// Cut removes only the frame length. The body still includes the optional
// compression header. Both slices borrow b.
func Cut(b []byte) (body, rest []byte, err error) {
	n := 0
	for shift := 0; shift < 21; shift += 7 {
		if len(b) == 0 {
			return nil, nil, io.ErrUnexpectedEOF
		}
		x := b[0]
		b = b[1:]
		n |= int(x&0x7f) << shift
		if x >= 128 {
			continue
		}
		if n == 0 {
			return nil, nil, ErrLength
		}
		if len(b) < n {
			return nil, nil, io.ErrUnexpectedEOF
		}
		return b[:n:n], b[n:], nil
	}
	return nil, nil, ErrLength
}

// Decode returns the packet in a body from Cut. It has the lifetime of Next's result.
func (s *Splitter) Decode(body []byte, threshold int) ([]byte, error) {
	if threshold < 0 {
		return body, nil
	}
	r := &s.decoder
	r.threshold, r.limit = threshold, MaxPacket
	packet, err := r.inflate(body, s)
	if err != nil {
		return nil, err
	}
	return packet[:len(packet):len(packet)], nil
}
