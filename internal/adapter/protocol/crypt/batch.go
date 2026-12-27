package crypt

import "crypto/aes"

const (
	lanes    = 8
	minLanes = 3 // below this, one stream after the other is faster
)

// Batch encrypts several streams at once. It is not safe for concurrent use: keep one per worker.
type Batch struct {
	keys  [lanes * keySpace]byte
	regs  [lanes * aes.BlockSize]byte
	at    [lanes]*byte
	lane  [lanes]lane
	spare [maxStep]byte
}

type lane struct {
	stream *CFB8
	rest   []byte
}

// Encrypt encrypts bufs[i] in place with streams[i]. Neither streams nor buffers may repeat or overlap.
func (b *Batch) Encrypt(streams []*CFB8, bufs [][]byte) {
	if !accelerated || len(streams) < minLanes {
		for i, s := range streams {
			s.XORKeyStream(bufs[i], bufs[i])
		}
		return
	}
	next := 0
	for {
		busy, step := 0, maxStep
		for i := range b.lane {
			l := &b.lane[i]
			if len(l.rest) == 0 {
				b.unload(i)
				for next < len(streams) && len(l.rest) == 0 {
					l.stream, l.rest = streams[next], bufs[next]
					next++
				}
				if len(l.rest) == 0 {
					l.stream, l.rest = nil, nil
					b.at[i] = &b.spare[0]
					continue
				}
				b.load(i)
			}
			b.at[i] = &l.rest[0]
			busy++
			step = min(step, len(l.rest))
		}
		if busy < minLanes {
			break
		}
		encrypt8(&b.keys, &b.regs, &b.at, step)
		for i := range b.lane {
			if l := &b.lane[i]; l.stream != nil {
				l.rest = l.rest[step:]
			}
		}
	}
	for i := range b.lane {
		b.unload(i)
		l := &b.lane[i]
		if l.stream != nil {
			l.stream.XORKeyStream(l.rest, l.rest)
		}
		*l = lane{}
		b.at[i] = nil
	}
}

func (b *Batch) load(i int) {
	s := b.lane[i].stream
	for round := range keySpace / aes.BlockSize {
		copy(b.keys[(round*lanes+i)*aes.BlockSize:][:aes.BlockSize], s.keys[round*aes.BlockSize:])
	}
	copy(b.regs[i*aes.BlockSize:][:aes.BlockSize], s.reg[:])
}

func (b *Batch) unload(i int) {
	if s := b.lane[i].stream; s != nil {
		copy(s.reg[:aes.BlockSize], b.regs[i*aes.BlockSize:])
	}
}
