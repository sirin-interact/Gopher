package network

import "github.com/sirin-interact/gopher/internal/platform/buf"

// Bound the number of references even when a tick consists of tiny packets.
// Once full, the rest goes into the writable tail.
const maxParts = 128

// buffers owns one reference per part, followed by an optional private buffer.
// Plain sockets and tunnels use only the tail. A direct encrypted link can read
// shared frames in place, interspersed with runs of private bytes.
type buffers struct {
	parts []*buf.Frame
	fixed int // bytes in parts
	tail  *buf.Frame
}

func (b *buffers) size() int { return b.fixed + size(b.tail) }

// fits includes the current tail, which has to be sealed before another part.
func (b *buffers) fits(n int) bool {
	if b.tail != nil {
		n++
	}
	return len(b.parts)+n <= maxParts
}

func (b *buffers) seal() {
	if b.tail != nil {
		b.parts = append(b.parts, b.tail)
		b.fixed += len(b.tail.B)
		b.tail = nil
	}
}

func (b *buffers) share(f *buf.Frame) {
	b.seal()
	f.Retain(1)
	b.parts = append(b.parts, f)
	b.fixed += len(f.B)
}

// takeTick moves the tick behind any earlier messages without copying shared bytes.
func (l *link) takeTick() {
	b, from := &l.ready, &l.tick
	switch {
	case from.size() == 0:
		return
	case !l.scatter():
		b.tail, from.tail = joined(b.tail, from.tail), nil
	case b.size() == 0:
		*b, *from = *from, *b
	case b.fits(len(from.parts)):
		b.seal()
		b.parts = append(b.parts, from.parts...)
		b.fixed += from.fixed
		b.tail = from.tail
		from.reset()
	default: // a slow client with several ticks waiting
		b.tail = room(b.tail, from.size())
		for _, f := range from.parts {
			b.tail.B = append(b.tail.B, f.B...)
		}
		if from.tail != nil {
			b.tail.B = append(b.tail.B, from.tail.B...)
		}
		from.release()
	}
}

func (l *link) takeSide() {
	if l.side == nil {
		return
	}
	if l.scatter() && l.ready.fits(0) {
		l.ready.seal()
	}
	l.ready.tail, l.side = joined(l.ready.tail, l.side), nil
}

func (b *buffers) reset() {
	clear(b.parts)
	b.parts, b.fixed, b.tail = b.parts[:0], 0, nil
}

func (b *buffers) release() {
	for _, f := range b.parts {
		f.Release()
	}
	if b.tail != nil {
		b.tail.Release()
	}
	b.reset()
}

func size(f *buf.Frame) int {
	if f == nil {
		return 0
	}
	return len(f.B)
}

// room returns a frame that holds what f holds and has space for n more bytes.
func room(f *buf.Frame, n int) *buf.Frame {
	if f == nil {
		return buf.Get(n)
	}
	if cap(f.B)-len(f.B) >= n {
		return f
	}
	bigger := buf.Get(max(len(f.B)+n, 2*cap(f.B)))
	bigger.B = append(bigger.B, f.B...)
	f.Release()
	return bigger
}

// joined appends b to a. Both belong to the result.
func joined(a, b *buf.Frame) *buf.Frame {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	a = room(a, len(b.B))
	a.B = append(a.B, b.B...)
	b.Release()
	return a
}
