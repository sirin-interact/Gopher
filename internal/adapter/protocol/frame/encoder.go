package frame

import (
	"sync"

	"github.com/klauspost/compress/zlib"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

// Encoder turns packets into frames. It is safe for concurrent use.
type Encoder struct {
	pool sync.Pool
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
	e := &Encoder{}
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
	d := e.pool.Get().(*deflater)
	defer e.pool.Put(d)
	return d.append(dst, packet)
}

func appendPlain(dst, packet []byte, threshold int) ([]byte, error) {
	size := len(packet)
	if threshold >= 0 {
		size++
	}
	if len(packet) == 0 || size > MaxFrame {
		return dst, ErrLength
	}
	dst = wire.AppendVarInt(dst, int32(size))
	if threshold >= 0 {
		dst = append(dst, 0)
	}
	return append(dst, packet...), nil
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
	dst = wire.AppendVarInt(dst, int32(total))
	dst = wire.AppendVarInt(dst, size)
	return append(dst, d.out.b...), nil
}
