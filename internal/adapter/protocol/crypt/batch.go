package crypt

import "crypto/aes"

const (
	// MaxLanes is the number of independent streams in the widest kernel.
	MaxLanes = pairLanes

	lanes     = 8  // without VAES
	pairLanes = 16 // with it, two in each register
	halfLanes = 8  // of the smaller kernel with it, where no AES operation waits for another lane
	minLanes  = 3  // below this, one stream after the other is faster
	minPairs  = 2

	blockSize = aes.BlockSize
	maxBlocks = 32                                // of each lane in one call with VAES
	stride    = blockSize + 2*blockSize*maxBlocks // room for the plain text of two lanes behind sixteen zeros
)

// Batch encrypts several streams at once. It is not safe for concurrent use: keep one per worker.
type Batch struct {
	keys  [pairLanes * keySpace]byte
	regs  [pairLanes * blockSize]byte
	from  [pairLanes]*byte
	to    [pairLanes]*byte
	lane  [pairLanes]lane
	stage [pairLanes / 2 * stride]byte
	tail  [pairLanes][3 * blockSize]byte // a last block that is not full, the register before it and its cipher text
	spare [maxStep]byte
}

type lane struct {
	stream   *CFB8
	dst, src []byte // what is left
}

// Encrypt encrypts src[i] into dst[i] with streams[i]. Each stream and destination must be distinct.
// A destination may be its own source but must not overlap any other input or output.
// Read-only sources may be shared by any number of streams.
func (b *Batch) Encrypt(streams []*CFB8, dst, src [][]byte) {
	switch {
	case vaes && len(streams) >= minPairs:
		b.encryptPairs(streams, dst, src)
	case accelerated && len(streams) >= minLanes:
		b.encryptLanes(streams, dst, src)
	default:
		for i, s := range streams {
			s.XORKeyStream(dst[i], src[i])
		}
	}
}

// encryptLanes works in place, so it copies what has to go elsewhere first.
func (b *Batch) encryptLanes(streams []*CFB8, dst, src [][]byte) {
	keys, regs, at := (*[lanes * keySpace]byte)(b.keys[:]), (*[lanes * blockSize]byte)(b.regs[:]), (*[lanes]*byte)(b.to[:])
	next := 0
	for {
		busy, step := 0, maxStep
		for i := range lanes {
			l := &b.lane[i]
			if len(l.src) == 0 {
				if next = b.refill(i, next, streams, dst, src); l.stream == nil {
					at[i] = &b.spare[0]
					continue
				}
				if &l.dst[0] != &l.src[0] {
					copy(l.dst, l.src)
					l.src = l.dst
				}
				b.load(i, lanes)
			}
			at[i] = &l.dst[0]
			busy++
			step = min(step, len(l.src))
		}
		if busy < minLanes {
			break
		}
		encrypt8(keys, regs, at, step)
		for i := range lanes {
			if l := &b.lane[i]; l.stream != nil {
				l.dst = l.dst[step:]
				l.src = l.dst
			}
		}
	}
	b.finish()
}

// encryptPairs gives every lane whole blocks. A lane with less than one left gets it from tail, and then all lanes go on
// by one block only.
func (b *Batch) encryptPairs(streams []*CFB8, dst, src [][]byte) {
	width := pairLanes
	if len(streams) <= halfLanes {
		width = halfLanes
	}
	next := 0
	for {
		busy, blocks, short := 0, maxBlocks, false
		for i := range width {
			l := &b.lane[i]
			if len(l.src) == 0 {
				if next = b.refill(i, next, streams, dst, src); l.stream == nil {
					b.from[i], b.to[i] = &b.spare[0], &b.spare[0]
					continue
				}
				b.load(i, pairLanes)
			}
			busy++
			if n := len(l.src) / blockSize; n != 0 {
				b.from[i], b.to[i] = &l.src[0], &l.dst[0]
				blocks = min(blocks, n)
				continue
			}
			short = true
			t := &b.tail[i]
			copy(t[:blockSize], l.src)
			copy(t[blockSize:2*blockSize], b.regs[i*blockSize:])
			b.from[i], b.to[i] = &t[0], &t[2*blockSize]
		}
		if busy < minPairs {
			break
		}
		if width > halfLanes && busy <= halfLanes && next == len(streams) {
			b.gather()
			width = halfLanes
			continue
		}
		if short {
			blocks = 1
		}
		if width == pairLanes {
			encryptVAES16(&b.keys, &b.regs, &b.stage, &b.from, &b.to, blocks)
		} else {
			encryptVAES8(&b.keys, &b.regs, &b.stage, &b.from, &b.to, blocks)
		}
		for i := range width {
			l := &b.lane[i]
			switch n := len(l.src); {
			case l.stream == nil:
			case n >= blockSize:
				l.dst, l.src = l.dst[blocks*blockSize:], l.src[blocks*blockSize:]
			default: // the lane went on past its end, so its register is what the cipher text says
				t := &b.tail[i]
				copy(l.dst, t[2*blockSize:2*blockSize+n])
				copy(l.stream.reg[:blockSize], t[blockSize+n:])
				*l = lane{}
			}
		}
	}
	b.finish()
}

// refill gives a lane whose stream is done the next one that has something to encrypt, or none.
func (b *Batch) refill(i, next int, streams []*CFB8, dst, src [][]byte) int {
	b.unload(i)
	l := &b.lane[i]
	*l = lane{}
	for ; next < len(streams); next++ {
		if len(src[next]) != 0 {
			l.stream, l.dst, l.src = streams[next], dst[next][:len(src[next])], src[next]
			return next + 1
		}
	}
	return next
}

// gather moves the streams that are left to the first lanes, for the smaller kernel.
func (b *Batch) gather() {
	free := 0
	for i := halfLanes; i < pairLanes; i++ {
		l := &b.lane[i]
		if l.stream == nil {
			continue
		}
		b.unload(i)
		for b.lane[free].stream != nil {
			free++
		}
		b.lane[free], *l = *l, lane{}
		b.load(free, pairLanes)
	}
}

// finish leaves the few streams that are left to themselves and forgets everything.
func (b *Batch) finish() {
	for i := range b.lane {
		b.unload(i)
		l := &b.lane[i]
		if l.stream != nil {
			l.stream.XORKeyStream(l.dst, l.src)
		}
		*l = lane{}
		b.from[i], b.to[i] = nil, nil
	}
}

func (b *Batch) load(i, width int) {
	s := b.lane[i].stream
	for round := range keySpace / blockSize {
		copy(b.keys[(round*width+i)*blockSize:][:blockSize], s.keys[round*blockSize:])
	}
	copy(b.regs[i*blockSize:][:blockSize], s.reg[:])
}

func (b *Batch) unload(i int) {
	if s := b.lane[i].stream; s != nil {
		copy(s.reg[:blockSize], b.regs[i*blockSize:])
	}
}
