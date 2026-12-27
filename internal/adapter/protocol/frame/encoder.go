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

func NewEncoder(level int) (*Encoder, error) {
	if _, err := zlib.NewWriterLevel(nil, level); err != nil {
		return nil, err
	}
	e := &Encoder{}
	e.pool.New = func() any {
		d := &deflater{}
		d.z, _ = zlib.NewWriterLevel(&d.out, level)
		return d
	}
	return e, nil
}

// Append frames packet and appends it to dst. A negative threshold means compression is off.
func (e *Encoder) Append(dst, packet []byte, threshold int) ([]byte, error) {
	if len(packet) == 0 || len(packet) > MaxPacket {
		return dst, ErrLength
	}
	if threshold < 0 {
		if len(packet) > MaxFrame {
			return dst, ErrLength
		}
		return append(wire.AppendVarInt(dst, int32(len(packet))), packet...), nil
	}
	if len(packet) < threshold {
		dst = append(wire.AppendVarInt(dst, int32(len(packet)+1)), 0)
		return append(dst, packet...), nil
	}
	d := e.pool.Get().(*deflater)
	defer e.pool.Put(d)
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
