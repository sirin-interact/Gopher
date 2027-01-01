// Package frame splits a byte stream into packets and handles compression and encryption.
package frame

import (
	"bytes"
	"errors"
	"io"
	"sync"

	"github.com/klauspost/compress/zlib"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

const (
	MaxFrame  = 1<<21 - 1
	MaxPacket = 1 << 23
	MaxEarly  = 128 << 10 // of a packet before the play state; the longest valid one is a host from BungeeCord

	baseBuffer = 4 << 10
)

var (
	ErrLength      = errors.New("frame: invalid length")
	ErrCompression = errors.New("frame: invalid compressed packet")
)

// Reader yields packets one at a time, so options can be switched exactly between two of them.
type Reader struct {
	src       io.Reader
	dec       *crypt.CFB8
	buf       []byte
	pos, end  int
	threshold int
	limit     int
	plain     []byte
}

// NewReader refuses packets above limit bytes, also when they are compressed.
func NewReader(src io.Reader, limit int) *Reader {
	return &Reader{src: src, buf: make([]byte, baseBuffer), threshold: -1, limit: min(limit, MaxPacket)}
}

// SetLimit changes the limit from the next packet on.
func (r *Reader) SetLimit(limit int) { r.limit = min(limit, MaxPacket) }

// SetCompression enables compressed framing from the next packet on. A negative threshold disables it.
func (r *Reader) SetCompression(threshold int) { r.threshold = threshold }

// SetDecrypter decrypts everything after the packet returned last.
func (r *Reader) SetDecrypter(dec *crypt.CFB8) {
	r.dec = dec
	dec.XORKeyStream(r.buf[r.pos:r.end], r.buf[r.pos:r.end])
}

// Next returns a packet that stays valid until the following call.
func (r *Reader) Next() ([]byte, error) {
	n, err := r.length(true)
	if err != nil {
		return nil, err
	}
	if err := r.fill(n); err != nil {
		return nil, err
	}
	return r.take(n)
}

// Feed copies a piece of the play stream from a borrowed receive buffer.
// It may follow Next or precede it, including in the middle of a frame.
func (r *Reader) Feed(b []byte) error {
	have := r.end - r.pos
	if len(b) > MaxFrame+3+baseBuffer-have {
		return ErrLength
	}
	if have == 0 && len(r.buf) > baseBuffer && len(b) <= baseBuffer {
		r.buf = make([]byte, baseBuffer)
		r.pos, r.end = 0, 0
	}
	if len(r.buf)-r.end < len(b) {
		copy(r.buf, r.buf[r.pos:r.end])
		r.pos, r.end = 0, have
	}
	data := append(r.buf[:r.end], b...)
	if r.dec != nil {
		r.dec.XORKeyStream(data[r.end:], data[r.end:])
	}
	r.buf, r.end = data[:cap(data)], len(data)
	return nil
}

// Buffered is Next without reading the socket. An incomplete packet returns
// nil, nil and leaves the cursor at the start of the length prefix.
func (r *Reader) Buffered() ([]byte, error) {
	start := r.pos
	n, err := r.length(false)
	if err != nil {
		return nil, err
	}
	if n == 0 || r.end-r.pos < n {
		r.pos = start
		return nil, nil
	}
	return r.take(n)
}

func (r *Reader) take(n int) ([]byte, error) {
	if len(r.plain) > baseBuffer {
		r.plain = nil
	}
	b := r.buf[r.pos : r.pos+n : r.pos+n]
	r.pos += n
	if r.threshold < 0 {
		return b, nil
	}
	return r.inflate(b, nil)
}

func (r *Reader) length(read bool) (int, error) {
	n := 0
	for shift := 0; shift < 21; shift += 7 {
		if r.pos == r.end {
			if !read {
				return 0, nil
			}
			if err := r.fill(1); err != nil {
				if shift > 0 && err == io.EOF {
					err = io.ErrUnexpectedEOF
				}
				return 0, err
			}
		}
		b := r.buf[r.pos]
		r.pos++
		n |= int(b&0x7F) << shift
		if b < 0x80 {
			if n == 0 || n > r.limit {
				return 0, ErrLength
			}
			return n, nil
		}
	}
	return 0, ErrLength
}

// fill makes at least n unread bytes available.
func (r *Reader) fill(n int) error {
	have := r.end - r.pos
	if have >= n {
		return nil
	}
	if have == 0 && len(r.buf) > baseBuffer && n <= baseBuffer {
		r.buf = make([]byte, baseBuffer)
		r.pos, r.end = 0, 0
	}
	if len(r.buf)-r.pos < n {
		copy(r.buf, r.buf[r.pos:r.end])
		r.pos, r.end = 0, have
	}
	for r.end-r.pos < n {
		if r.end == len(r.buf) {
			// n is only a claim, so memory grows with the data that really arrives
			grown := make([]byte, min(n, 2*len(r.buf)))
			copy(grown, r.buf)
			r.buf = grown
		}
		m, err := r.src.Read(r.buf[r.end:])
		if m > 0 {
			if r.dec != nil {
				r.dec.XORKeyStream(r.buf[r.end:r.end+m], r.buf[r.end:r.end+m])
			}
			r.end += m
			continue
		}
		if err == io.EOF && n > 1 {
			return io.ErrUnexpectedEOF
		}
		if err != nil {
			return err
		}
	}
	return nil
}

type inflater struct {
	src bytes.Reader
	z   io.ReadCloser
}

var inflaters = sync.Pool{New: func() any { return new(inflater) }}

func (r *Reader) inflate(b []byte, split *Splitter) ([]byte, error) {
	head := wire.NewReader(b)
	size := int(head.VarInt())
	if head.Err() != nil {
		return nil, ErrCompression
	}
	body := head.Rest()
	if size == 0 {
		if len(body) == 0 {
			return nil, ErrLength
		}
		return body, nil
	}
	if size < r.threshold || size < 0 || size > r.limit {
		return nil, ErrCompression
	}
	in := inflaters.Get().(*inflater)
	defer func() {
		in.src.Reset(nil) // a splitter may borrow a large batch
		inflaters.Put(in)
	}()
	in.src.Reset(body)
	if in.z == nil {
		z, err := zlib.NewReader(&in.src)
		if err != nil {
			return nil, ErrCompression
		}
		in.z = z
	} else if in.z.(zlib.Resetter).Reset(&in.src, nil) != nil {
		return nil, ErrCompression
	}
	if cap(r.plain) < size {
		if split != nil && size > baseBuffer {
			r.plain = split.borrow(size)
		} else {
			r.plain = make([]byte, max(size, 512))
		}
	}
	r.plain = r.plain[:size]
	if _, err := io.ReadFull(in.z, r.plain); err != nil {
		return nil, ErrCompression
	}
	var one [1]byte
	if n, err := in.z.Read(one[:]); n != 0 || err != io.EOF {
		return nil, ErrCompression
	}
	return r.plain, nil
}
