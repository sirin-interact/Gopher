package anvil

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/klauspost/compress/gzip"
	"github.com/klauspost/compress/zlib"
)

// Compression is how chunks are stored. Any of them can be read, whatever is chosen for writing.
type Compression uint8

const (
	compressGzip Compression = iota + 1
	Deflate
	None
	LZ4
)

// ParseCompression reads the value of region-file-compression in server.properties.
func ParseCompression(name string) (Compression, error) {
	switch name {
	case "deflate":
		return Deflate, nil
	case "none":
		return None, nil
	case "lz4":
		return LZ4, nil
	}
	return Deflate, fmt.Errorf("unknown region file compression %q, supported are deflate, lz4 and none", name)
}

const largest = 512 << 20

const deflateLevel = 5 // about as small as vanilla in half of the time

var (
	deflaters = sync.Pool{New: func() any {
		w, _ := zlib.NewWriterLevel(nil, deflateLevel) // fails only for an invalid level
		return w
	}}
	inflaters sync.Pool // io.ReadCloser and zlib.Resetter
	gunzips   = sync.Pool{New: func() any { return new(gzip.Reader) }}
)

type appender struct{ b []byte }

func (a *appender) Write(p []byte) (int, error) {
	a.b = append(a.b, p...)
	return len(p), nil
}

func (c Compression) compress(dst, raw []byte) []byte {
	switch c {
	case None:
		return append(dst, raw...)
	case LZ4:
		return appendLZ4(dst, raw)
	}
	w := deflaters.Get().(*zlib.Writer)
	defer deflaters.Put(w)
	out := appender{dst}
	w.Reset(&out)
	_, _ = w.Write(raw) // an appender does not fail
	_ = w.Close()
	return out.b
}

// decompress returns the content of a payload, which may lie in buf.
func (c Compression) decompress(payload []byte, buf *[]byte) (raw []byte, err error) {
	switch c {
	case compressGzip:
		r := gunzips.Get().(*gzip.Reader)
		defer gunzips.Put(r)
		if err = r.Reset(bytes.NewReader(payload)); err == nil {
			*buf, err = readAll(r, (*buf)[:0])
		}
	case Deflate:
		r, ok := inflaters.Get().(io.ReadCloser)
		if ok {
			err = r.(zlib.Resetter).Reset(bytes.NewReader(payload), nil)
		} else if r, err = zlib.NewReader(bytes.NewReader(payload)); err != nil {
			return nil, damaged("%v", err)
		}
		defer inflaters.Put(r)
		if err == nil {
			*buf, err = readAll(r, (*buf)[:0])
		}
	case None:
		return payload, nil
	case LZ4:
		*buf, err = readLZ4((*buf)[:0], payload)
	default:
		return nil, damaged("unknown compression %d", c)
	}
	if err != nil {
		return nil, damaged("%v", err)
	}
	return *buf, nil
}

// unpackChunk returns the content of a record. What the table says about a file of its own can be older than that file after a crash.
func unpackChunk(kind byte, payload []byte, buf *[]byte) ([]byte, error) {
	raw, err := Compression(kind&^external).decompress(payload, buf)
	if kind&external == 0 || err == nil && isChunk(raw) {
		return raw, err
	}
	for _, c := range [...]Compression{Deflate, compressGzip, LZ4, None} {
		if raw, err := c.decompress(payload, buf); err == nil && isChunk(raw) {
			return raw, nil
		}
	}
	return raw, err
}

func isChunk(raw []byte) bool { return len(raw) > 0 && raw[0] == compoundTag }

func readAll(r io.Reader, b []byte) ([]byte, error) {
	for {
		if len(b) == cap(b) {
			b = slices.Grow(b, max(len(b), 64<<10))
		}
		n, err := r.Read(b[len(b):cap(b)])
		b = b[:len(b)+n]
		if err == io.EOF {
			return b, nil
		}
		if err != nil {
			return b, err
		}
		if len(b) > largest {
			return b, fmt.Errorf("more than %d bytes", largest)
		}
	}
}
