package native

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/adler32"
	"hash/crc32"
	"io"
	"iter"

	"github.com/klauspost/compress/flate"

	"github.com/sirin-interact/gopher/roma/vm"
)

func registerZip(m *vm.VM) {
	const c, d, i, o = "java/util/zip/CRC32.", "java/util/zip/Adler32.", "java/util/zip/Inflater.", "java/util/zip/Deflater."
	crc := func(t *vm.Thread, sum int32, b []byte) uint64 {
		return uint64(crc32.Update(uint32(sum), crc32.IEEETable, b))
	}
	adler := func(t *vm.Thread, sum int32, b []byte) uint64 { return uint64(adlerUpdate(uint32(sum), b)) }
	for _, k := range []struct {
		one, array, buffer string
		f                  func(*vm.Thread, int32, []byte) uint64
	}{{c + "update(II)I", c + "updateBytes0(I[BII)I", c + "updateByteBuffer0(IJII)I", crc}, {d + "update(II)I", d + "updateBytes(I[BII)I", d + "updateByteBuffer(IJII)I", adler}} {
		m.Register(k.one, func(t *vm.Thread, a vm.Args) uint64 { return k.f(t, a.Int(0), []byte{byte(a.Int(1))}) })
		m.Register(k.array, func(t *vm.Thread, a vm.Args) uint64 {
			return k.f(t, a.Int(0), t.VM.Bytes(a.Ref(1))[a.Int(2):][:a.Int(3)])
		})
		m.Register(k.buffer, func(t *vm.Thread, a vm.Args) uint64 {
			return k.f(t, a.Int(0), memory(t, 0, a.Long(1)+int64(a.Int(3)), int64(a.Int(4))))
		})
	}

	var open handles
	inflaterAt := func(n int64) *inflater { x, _ := open.get(n).(*inflater); return x }
	deflaterAt := func(n int64) *deflater { x, _ := open.get(n).(*deflater); return x }
	array := func(t *vm.Thread, a vm.Args, s int) []byte {
		if a.Int(s+2) == 0 {
			return nil
		}
		return t.VM.Bytes(a.Ref(s))[a.Int(s+1):][:a.Int(s+2)]
	}
	buffer := func(t *vm.Thread, a vm.Args, s int) []byte { return memory(t, 0, a.Long(s), int64(a.Int(s+2))) }
	inflate := func(in, out func(*vm.Thread, vm.Args, int) []byte) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 { // this, handle in two slots, input in three, output in three
			x := inflaterAt(a.Long(1))
			if x == nil {
				t.Throw("java/lang/NullPointerException", "Inflater has been closed")
				return 0
			}
			used, written, err := x.run(in(t, a, 3), out(t, a, 6))
			if err != nil {
				k := t.VM.ClassOf(a.Ref(0))
				t.VM.SetInt(a.Ref(0), k.FindField("inputConsumed", "I").Offset, int32(used))
				t.VM.SetInt(a.Ref(0), k.FindField("outputConsumed", "I").Offset, int32(written))
				t.Throw("java/util/zip/DataFormatException", err.Error())
				return 0
			}
			r := uint64(used) | uint64(written)<<31
			if x.finished {
				r |= 1 << 62
			}
			if x.wants {
				r |= 1 << 63
			}
			return r
		}
	}
	m.Register(i+"init(Z)J", func(_ *vm.Thread, a vm.Args) uint64 { return uint64(open.add(&inflater{raw: a.Bool(0)})) })
	m.Register(i+"inflateBytesBytes(J[BII[BII)J", inflate(array, array))
	m.Register(i+"inflateBytesBuffer(J[BIIJI)J", inflate(array, buffer))
	m.Register(i+"inflateBufferBytes(JJI[BII)J", inflate(buffer, array))
	m.Register(i+"inflateBufferBuffer(JJIJI)J", inflate(buffer, buffer))
	m.Register(i+"getAdler(J)I", func(_ *vm.Thread, a vm.Args) uint64 {
		if x := inflaterAt(a.Long(0)); x != nil {
			return uint64(x.checksum())
		}
		return 1
	})
	dictionary := func(get func(*vm.Thread, vm.Args) []byte, set func(n int64, b []byte) error) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			if set(a.Long(0), bytes.Clone(get(t, a))) != nil {
				t.Throw("java/lang/IllegalArgumentException", "")
			}
			return 0
		}
	}
	part := func(t *vm.Thread, a vm.Args) []byte { return t.VM.Bytes(a.Ref(2))[a.Int(3):][:a.Int(4)] }
	direct := func(t *vm.Thread, a vm.Args) []byte { return memory(t, 0, a.Long(2), int64(a.Int(4))) }
	setIn := func(n int64, b []byte) error { return inflaterAt(n).setDictionary(b) }
	setOut := func(n int64, b []byte) error { return deflaterAt(n).setDictionary(b) }
	m.Register(i+"setDictionary(J[BII)V", dictionary(part, setIn))
	m.Register(i+"setDictionaryBuffer(JJI)V", dictionary(direct, setIn))
	m.Register(i+"reset(J)V", func(_ *vm.Thread, a vm.Args) uint64 {
		if x := inflaterAt(a.Long(0)); x != nil {
			x.end()
			*x = inflaterOf(x.raw)
		}
		return 0
	})
	m.Register(i+"end(J)V", func(_ *vm.Thread, a vm.Args) uint64 {
		if x, _ := open.drop(a.Long(0)).(interface{ end() }); x != nil {
			x.end()
		}
		return 0
	})

	deflate := func(in, out func(*vm.Thread, vm.Args, int) []byte) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 { // as above, then flush and parameters
			x := deflaterAt(a.Long(1))
			if x == nil {
				t.Throw("java/lang/NullPointerException", "Deflater has been closed")
				return 0
			}
			used, written := x.run(in(t, a, 3), out(t, a, 6), a.Int(9), a.Int(10))
			r := uint64(used) | uint64(written)<<31
			if x.finished && x.out.Len() == 0 {
				r |= 1 << 62
			}
			return r
		}
	}
	m.Register(o+"init(IIZ)J", func(_ *vm.Thread, a vm.Args) uint64 {
		return uint64(open.add(&deflater{level: int(a.Int(0)), strategy: int(a.Int(1)), raw: a.Bool(2)}))
	})
	m.Register(o+"deflateBytesBytes(J[BII[BIIII)J", deflate(array, array))
	m.Register(o+"deflateBytesBuffer(J[BIIJIII)J", func(t *vm.Thread, a vm.Args) uint64 { return deflate(array, buffer)(t, a) })
	m.Register(o+"deflateBufferBytes(JJI[BIIII)J", deflate(buffer, array))
	m.Register(o+"deflateBufferBuffer(JJIJIII)J", deflate(buffer, buffer))
	m.Register(o+"getAdler(J)I", func(_ *vm.Thread, a vm.Args) uint64 {
		if x := deflaterAt(a.Long(0)); x != nil {
			return uint64(max(1, x.sum))
		}
		return 1
	})
	m.Register(o+"setDictionary(J[BII)V", dictionary(part, setOut))
	m.Register(o+"setDictionaryBuffer(JJI)V", dictionary(direct, setOut))
	m.Register(o+"reset(J)V", func(_ *vm.Thread, a vm.Args) uint64 {
		if x := deflaterAt(a.Long(0)); x != nil {
			*x = deflaterOf(x)
		}
		return 0
	})
	m.Register(o+"end(J)V", func(_ *vm.Thread, a vm.Args) uint64 { open.drop(a.Long(0)); return 0 })
}

// adlerUpdate continues a checksum, which the package of Go cannot.
func adlerUpdate(sum uint32, b []byte) uint32 {
	s1, s2 := sum&0xffff, sum>>16
	for len(b) > 0 {
		n := min(len(b), 5552) // so that nothing overflows
		for _, c := range b[:n] {
			s1 += uint32(c)
			s2 += s1
		}
		s1 %= 65521
		s2 %= 65521
		b = b[n:]
	}
	return s2<<16 | s1
}

// inflater unpacks data that comes in pieces. The unpacker of Go asks for its input, so it runs as a coroutine that stops when there is none.
type inflater struct {
	raw      bool
	finished bool
	wants    bool // a dictionary
	sum      uint32
	id       uint32 // of the dictionary
	dict     []byte
	err      error

	head []byte // the header or the checksum at the end, as far as it has come
	body bool   // the header is done
	tail bool   // the packed data are done

	began bool // whether first is known, the first byte of the packed data, which says how they begin
	first byte

	in, out []byte
	taken   int // of in
	put     int // into out
	next    func() (error, bool)
	stop    func()
}

func inflaterOf(raw bool) inflater { return inflater{raw: raw} }

var errMore = errors.New("more input is needed")

// source gives the unpacker its input one by one, so that it never takes more than it needs.
type source struct {
	x     *inflater
	yield func(error) bool
}

func (s *source) ReadByte() (byte, error) {
	x := s.x
	for x.taken == len(x.in) {
		if !s.yield(errMore) {
			return 0, io.ErrClosedPipe
		}
	}
	x.taken++
	c := x.in[x.taken-1]
	if !x.began {
		x.began, x.first = true, c
	}
	return c, nil
}

func (s *source) Read(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	c, err := s.ReadByte()
	if err != nil {
		return 0, err
	}
	b[0] = c
	n := copy(b[1:], s.x.in[s.x.taken:])
	s.x.taken += n
	return n + 1, nil
}

func (x *inflater) start() {
	x.next, x.stop = iter.Pull(func(yield func(error) bool) {
		r := flate.NewReaderDict(&source{x, yield}, x.dict)
		buf := make([]byte, 8<<10) // out may be another one when the unpacker goes on after asking for input
		for {
			n, err := r.Read(buf)
			for b := buf[:n]; len(b) > 0; {
				for x.put == len(x.out) {
					if !yield(nil) {
						return
					}
				}
				k := copy(x.out[x.put:], b)
				x.put += k
				b = b[k:]
			}
			if err != nil {
				yield(err)
				return
			}
		}
	})
}

func (x *inflater) end() {
	if x.stop != nil {
		x.stop()
	}
}

func (x *inflater) checksum() uint32 {
	if x.raw {
		return 0
	}
	if x.wants {
		return x.id
	}
	if x.sum == 0 {
		return 1
	}
	return x.sum
}

// gather takes n bytes together. It reports false while some are missing.
func (x *inflater) gather(n int) bool {
	k := min(n-len(x.head), len(x.in)-x.taken)
	x.head = append(x.head, x.in[x.taken:x.taken+k]...)
	x.taken += k
	return len(x.head) == n
}

func (x *inflater) run(in, out []byte) (used, written int, err error) {
	if x.err != nil {
		return 0, 0, x.err
	}
	x.in, x.out, x.taken, x.put = in, out, 0, 0
	defer func() { x.in, x.out = nil, nil }()
	if x.sum == 0 {
		x.sum = 1
	}
	if x.finished || x.wants {
		return 0, 0, nil
	}
	if !x.raw && !x.body {
		if len(x.head) < 2 && !x.gather(2) {
			return x.taken, 0, nil
		}
		h := binary.BigEndian.Uint16(x.head)
		switch {
		case h%31 != 0:
			x.err = errors.New("incorrect header check")
		case h>>8&15 != 8:
			x.err = errors.New("unknown compression method")
		case h>>12 > 7:
			x.err = errors.New("invalid window size")
		}
		if x.err != nil {
			return x.taken, 0, x.err
		}
		if h&0x20 != 0 {
			if !x.gather(6) {
				return x.taken, 0, nil
			}
			x.id, x.wants = binary.BigEndian.Uint32(x.head[2:]), true
		}
		x.head, x.body = nil, true
		if x.wants {
			return x.taken, 0, nil
		}
	}
	if !x.tail {
		if x.next == nil {
			x.start()
		}
		e, ok := x.next()
		if !ok {
			e = io.ErrUnexpectedEOF
		}
		if !x.raw {
			x.sum = adlerUpdate(x.sum, out[:x.put])
		}
		switch e {
		case nil, errMore:
			return x.taken, x.put, nil
		case io.EOF:
			x.tail = true
		default:
			// Go does not say what is wrong. Most often something is no packed data at all, and its first byte tells what zlib would complain about.
			x.err = errors.New([...]string{"invalid stored block lengths", "invalid distance too far back", "invalid code lengths set", "invalid block type"}[x.first>>1&3])
			return x.taken, x.put, x.err
		}
	}
	if !x.raw {
		if !x.gather(4) {
			return x.taken, x.put, nil
		}
		if binary.BigEndian.Uint32(x.head) != x.sum {
			x.err = errors.New("incorrect data check")
			return x.taken, x.put, x.err
		}
	}
	x.finished = true
	return x.taken, x.put, nil
}

func (x *inflater) setDictionary(b []byte) error {
	if x == nil {
		return errors.New("closed")
	}
	if !x.raw {
		if !x.wants || adler32.Checksum(b) != x.id {
			return errors.New("another dictionary is needed")
		}
	} else if x.next != nil {
		return errors.New("too late")
	}
	x.dict, x.wants = b, false
	return nil
}

// deflater packs data. What the packer has written waits in out until somebody takes it.
type deflater struct {
	level, strategy int
	raw             bool
	started         bool
	finished        bool
	dict            []byte
	sum             uint32
	w               *flate.Writer
	out             bytes.Buffer
}

func deflaterOf(x *deflater) deflater {
	return deflater{level: x.level, strategy: x.strategy, raw: x.raw}
}

const (
	flushSync   = 2
	flushFull   = 3
	flushFinish = 4
	onlyHuffman = 2
)

func (x *deflater) start() {
	l := x.level
	if l < 0 || l > 9 {
		l = flate.DefaultCompression
	}
	if x.strategy == onlyHuffman && l != 0 {
		l = flate.HuffmanOnly
	}
	if !x.raw {
		h := uint16(0x7800)
		switch {
		case l == 0 || l == 1:
		case l >= 2 && l <= 5:
			h |= 1 << 6
		case l == flate.DefaultCompression || l == 6:
			h |= 2 << 6
		case l > 6:
			h |= 3 << 6
		}
		if x.dict != nil {
			h |= 0x20
		}
		h += 31 - h%31
		x.out.Write([]byte{byte(h >> 8), byte(h)})
		if x.dict != nil {
			x.out.Write(binary.BigEndian.AppendUint32(nil, adler32.Checksum(x.dict)))
		}
		x.sum = 1
	}
	if x.dict != nil {
		x.w, _ = flate.NewWriterDict(&x.out, l, x.dict)
	} else {
		x.w, _ = flate.NewWriter(&x.out, l)
	}
	x.started = true
}

// run takes input and gives output. params has a bit that says whether the others, strategy and level, are new.
func (x *deflater) run(in, out []byte, flush, params int32) (used, written int) {
	if params&1 != 0 {
		strategy, level := int(params>>1&3), int(params>>3)
		if x.started && level != x.level { // what was packed so far ends here, and a new writer goes on behind it
			x.w.Flush()
			x.level, x.strategy = level, strategy
			if level < 0 || level > 9 {
				level = flate.DefaultCompression
			}
			x.w, _ = flate.NewWriter(&x.out, level)
		} else {
			x.level, x.strategy = level, strategy
		}
		if !x.started { // zlib notes the new values and does nothing else in this call
			return 0, 0
		}
	}
	if !x.started {
		if len(in) == 0 && flush == 0 {
			return 0, 0
		}
		x.start()
	}
	// A little at a time, so that not everything waits in memory when there is no room for it.
	for !x.finished && x.out.Len() < len(out)+1 && used < len(in) {
		n := min(len(in)-used, 64<<10)
		x.w.Write(in[used : used+n])
		if !x.raw {
			x.sum = adlerUpdate(x.sum, in[used:used+n])
		}
		used += n
	}
	if used == len(in) && !x.finished && x.out.Len() <= len(out) {
		switch flush {
		case flushSync, flushFull:
			if used > 0 || x.out.Len() == 0 && len(in) > 0 {
				x.w.Flush()
			}
		case flushFinish:
			x.w.Close()
			if !x.raw {
				x.out.Write(binary.BigEndian.AppendUint32(nil, x.sum))
			}
			x.finished = true
		}
	}
	written, _ = x.out.Read(out)
	return used, written
}

func (x *deflater) setDictionary(b []byte) error {
	if x == nil || x.started {
		return errors.New("too late")
	}
	x.dict = b
	return nil
}
