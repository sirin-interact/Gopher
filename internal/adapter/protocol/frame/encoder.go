package frame

import (
	"bytes"
	"slices"
	"sync"

	"github.com/klauspost/compress/zlib"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

// Encoder turns packets into frames. It is safe for concurrent use.
type Encoder struct {
	pool  sync.Pool
	reuse *compressedFrames
}

type deflater struct {
	out sliceWriter
	z   *zlib.Writer
}

type sliceWriter struct{ b []byte }

func (s *sliceWriter) Write(p []byte) (int, error) {
	s.b = append(s.b, p...)
	return len(p), nil
}

func newDeflater(level int) (*deflater, error) {
	d := &deflater{}
	var err error
	d.z, err = zlib.NewWriterLevel(&d.out, level)
	return d, err
}

func NewEncoder(level int) (*Encoder, error) {
	first, err := newDeflater(level)
	if err != nil {
		return nil, err
	}
	e := &Encoder{reuse: newCompressedFrames()}
	e.pool.New = func() any {
		d, _ := newDeflater(level)
		return d
	}
	e.pool.Put(first)
	return e, nil
}

// Append frames packet and appends it to dst. A negative threshold means compression is off.
func (e *Encoder) Append(dst, packet []byte, threshold int) ([]byte, error) {
	if threshold < 0 || len(packet) < threshold {
		return appendPlain(dst, packet, threshold)
	}
	return e.reuse.append(dst, packet, nil, &e.pool)
}

// A worker owns its deflater. Other writers borrow one only on a miss.
func (c *compressedFrames) append(dst, packet []byte, d *deflater, pool *sync.Pool) ([]byte, error) {
	if c.ids != nil {
		if table := c.ids.table.Load(); table != nil {
			id := PacketID(packet) // dst may overwrite the packet
			b, err := c.encode(dst, packet, d, pool)
			if err == nil {
				table.remember(b[len(dst):], id, len(packet))
			}
			return b, err
		}
	}
	return c.encode(dst, packet, d, pool)
}

func (c *compressedFrames) encode(dst, packet []byte, d *deflater, pool *sync.Pool) ([]byte, error) {
	hit, slot := c.lookup(packet)
	if hit != nil {
		return append(dst, hit...), nil
	}
	if d == nil {
		d = pool.Get().(*deflater)
		defer pool.Put(d)
	}
	// Appending may overwrite the input when both share storage.
	if slot != nil {
		packet = bytes.Clone(packet)
	}
	start := len(dst)
	b, err := d.append(dst, packet)
	if err == nil && slot != nil {
		slot.remember(packet, b[start:])
	}
	return b, err
}

// Reserve a whole frame, including its length, before writing any of it.
func reserve(dst []byte, n int) []byte {
	if cap(dst) == 0 {
		return make([]byte, 0, n)
	}
	return slices.Grow(dst, n)
}

func appendPlain(dst, packet []byte, threshold int) ([]byte, error) {
	size := len(packet)
	if threshold >= 0 {
		size++
	}
	if len(packet) == 0 || size > MaxFrame {
		return dst, ErrLength
	}
	header := 1
	if size >= 0x80 {
		header = wire.VarIntSize(int32(size))
	}
	n := header + size
	if cap(dst)-len(dst) < n {
		dst = reserve(dst, n)
	}
	start := len(dst)
	framed := dst[:start+n]
	// The packet may share storage with dst. Move it before writing the prefix.
	copy(framed[len(framed)-len(packet):], packet)
	if header == 1 {
		framed[start] = byte(size)
	} else {
		wire.AppendVarInt(dst, int32(size))
	}
	if threshold >= 0 {
		framed[start+header] = 0
	}
	return framed, nil
}

func (d *deflater) append(dst, packet []byte) ([]byte, error) {
	if len(packet) == 0 || len(packet) > MaxPacket {
		return dst, ErrLength
	}
	d.out.b = d.out.b[:0]
	d.z.Reset(&d.out)
	if _, err := d.z.Write(packet); err != nil {
		return dst, err
	}
	if err := d.z.Close(); err != nil {
		return dst, err
	}
	size := int32(len(packet))
	total := wire.VarIntSize(size) + len(d.out.b)
	if total > MaxFrame {
		return dst, ErrLength
	}
	dst = reserve(dst, wire.VarIntSize(int32(total))+total)
	dst = wire.AppendVarInt(dst, int32(total))
	dst = wire.AppendVarInt(dst, size)
	return append(dst, d.out.b...), nil
}
