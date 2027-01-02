package ring

import (
	"errors"
	"fmt"
	"sync/atomic"
	"unsafe"
)

// Kind is the type of a record.
type Kind uint8

const (
	Call    Kind = 1 + iota // a call or an op, answered by Return or Error with the same id
	Return                  // payload: the result
	Oneway                  // a note or an op without answer
	Pad                     // fills the end of the ring
	Error                   // payload: u8 code, str message
	Event                   // like Call, the method is the number of the event
	Prewake                 // down only: work follows within 300 us
	Hello                   // up only, once per session, payload: u64 schema hash
	kinds
)

// More marks every fragment of a message except the last one.
const More = 1

// Unsettled marks what the core says in the middle of a chain of updates of blocks.
const Unsettled = 2

// HeaderSize is the number of bytes in front of every payload.
const HeaderSize = 16

// ErrCorrupt means the other side broke the rules of the ring. It must not be used any more.
var ErrCorrupt = errors.New("ring: corrupt")

// Header precedes the payload of a record.
type Header struct {
	Kind   Kind
	Flags  uint8
	Method uint16
	ID     uint32
}

func (h Header) word(n int) uint64 {
	return uint64(uint32(n)) | uint64(h.Kind)<<32 | uint64(h.Flags)<<40 | uint64(h.Method)<<48
}

// end is one side of a ring. A side that writes one of the counters or flags and then reads one of the other side uses Swap
// instead of Store, because the race detector makes Store on mapped memory too weak and a doorbell would get lost.
type end struct {
	tail, head, issued *atomic.Uint64
	consumer, producer *atomic.Uint32
	data               *byte
	size               uint64
}

func (e end) split() (*Producer, *Consumer) { return &Producer{end: e}, &Consumer{end: e} }

func (e *end) at(pos uint64) unsafe.Pointer {
	return unsafe.Add(unsafe.Pointer(e.data), pos&(e.size-1))
}

func space(n int) uint64 { return (uint64(n) + HeaderSize + 7) &^ 7 }

// Producer is the writing end. One goroutine at a time.
type Producer struct {
	end
	pos  uint64 // where the next record starts
	seen uint64 // last known head
}

// free returns the number of free bytes, reading the shared head only when need does not fit into what is known.
func (p *Producer) free(need uint64) (uint64, error) {
	if n := p.size - (p.pos - p.seen); n >= need {
		return n, nil
	}
	head := p.head.Load()
	if used := p.pos - head; used > p.size || head&7 != 0 {
		return 0, fmt.Errorf("%w: head %d, tail %d, capacity %d", ErrCorrupt, head, p.pos, p.size)
	}
	p.seen = head
	return p.size - (p.pos - head), nil
}

// Issue publishes the sequence of a whole packet message. The writer
// counts it once even if some or all fragments still wait for ring space.
func (p *Producer) Issue(n uint64) { p.issued.Store(n) }

// Issued includes complete messages still waiting in the producer backlog.
func (c *Consumer) Issued() uint64 { return c.issued.Load() }

// Reserve appends a record and returns its payload to fill in. ok is false when the ring is full.
func (p *Producer) Reserve(h Header, n int) (payload []byte, ok bool, err error) {
	need := space(n)
	if need > p.size/2 {
		return nil, false, fmt.Errorf("ring: a record of %d bytes does not fit", n)
	}
	rest := p.size - p.pos&(p.size-1)
	total := need
	if rest < need {
		total += rest
	}
	if free, err := p.free(total); err != nil || free < total {
		return nil, false, err
	}
	if rest < need {
		*(*uint64)(p.at(p.pos)) = Header{Kind: Pad}.word(int(rest))
		p.pos += rest
	}
	at := p.at(p.pos)
	*(*uint64)(at) = h.word(n)
	*(*uint64)(unsafe.Add(at, 8)) = uint64(h.ID)
	p.pos += need
	return unsafe.Slice((*byte)(unsafe.Add(at, HeaderSize)), n), true, nil
}

// Publish makes all reserved records visible and reports whether the consumer must be woken.
func (p *Producer) Publish() (bell bool) {
	p.tail.Swap(p.pos)
	return p.consumer.Load() != 0 && p.consumer.Swap(0) != 0
}

// Room reports whether a record of n bytes fits, wherever it would start.
func (p *Producer) Room(n int) bool {
	free, err := p.free(min(p.size, 2*space(n)))
	return err != nil || free >= min(p.size, 2*space(n))
}

// Taken returns how much the consumer has taken since the start, and whether more waits for it.
func (p *Producer) Taken() (n uint64, waits bool) {
	n = p.head.Load()
	return n, n != p.pos
}

// Arm asks the consumer for a doorbell when it frees space. Check Room again before sleeping.
func (p *Producer) Arm()    { p.producer.Swap(1) }
func (p *Producer) Disarm() { p.producer.Store(0) }

// Record is one received record. Payload is shared memory and valid until Release.
type Record struct {
	Header
	Payload []byte
}

// Consumer is the reading end. One goroutine at a time.
type Consumer struct {
	end
	pos   uint64 // start of the next record
	seen  uint64 // last known tail
	freed uint64 // last published head
	last  uint64 // size of the record returned by Next
}

// Next returns the next record. It stays in the ring until Release.
func (c *Consumer) Next() (rec Record, ok bool, err error) {
	for {
		if c.pos == c.seen {
			tail := c.tail.Load()
			if tail-c.pos > c.size || tail&7 != 0 {
				return rec, false, fmt.Errorf("%w: tail %d, head %d, capacity %d", ErrCorrupt, tail, c.pos, c.size)
			}
			if c.seen = tail; c.pos == tail {
				return rec, false, nil
			}
		}
		at := c.at(c.pos)
		word := *(*uint64)(at)
		n, rest := uint64(uint32(word)), c.size-c.pos&(c.size-1)
		kind := Kind(word >> 32)
		if kind == Pad {
			if n != rest || n > c.seen-c.pos {
				return rec, false, fmt.Errorf("%w: padding of %d bytes at %d", ErrCorrupt, n, c.pos)
			}
			c.pos += n
			continue
		}
		c.last = space(int(n))
		if c.last > rest || c.last > c.size/2 || c.last > c.seen-c.pos {
			return rec, false, fmt.Errorf("%w: record of %d bytes at %d", ErrCorrupt, n, c.pos)
		}
		if kind == 0 || kind >= kinds {
			return rec, false, fmt.Errorf("%w: record kind %d", ErrCorrupt, kind)
		}
		rec.Header = Header{Kind: kind, Flags: uint8(word >> 40), Method: uint16(word >> 48), ID: uint32(*(*uint64)(unsafe.Add(at, 8)))}
		rec.Payload = unsafe.Slice((*byte)(unsafe.Add(at, HeaderSize)), n)
		return rec, true, nil
	}
}

// Release consumes the record returned by Next and reports whether the producer must be woken.
func (c *Consumer) Release() (bell bool) {
	c.pos += c.last
	c.last = 0
	if c.pos != c.seen && c.pos-c.freed < c.size/8 {
		return false
	}
	c.freed = c.pos
	c.head.Swap(c.pos)
	return c.producer.Load() != 0 && c.producer.Swap(0) != 0
}

func (c *Consumer) Readable() bool { return c.pos != c.seen || c.tail.Load() != c.pos }

// Arm asks the producer for a doorbell. Check Readable again before sleeping.
func (c *Consumer) Arm()    { c.consumer.Swap(1) }
func (c *Consumer) Disarm() { c.consumer.Store(0) }
