package rawpipe

import (
	"encoding/binary"
	"errors"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// chunkCache mirrors one FIFO dictionary per packet lane. Keep one byte
// budget across lanes, including tickets that outlive dictionary entries.
type chunkCache struct {
	lanes  [ring.Threads]dictionary
	pinned atomic.Int64
}

func (d *chunkCache) clear() {
	for i := range d.lanes {
		d.lanes[i].clear()
	}
}

func (d *chunkCache) pin(n int64) bool {
	for {
		used := d.pinned.Load()
		if used+n > mostWithPlugins {
			return false
		}
		if d.pinned.CompareAndSwap(used, used+n) {
			return true
		}
	}
}

// Identity is the *finished* frame, after visibility and disguise decisions.
// A slot holds a reference so the pool cannot reuse its address. Definitions
// and their uses must go into the ring under the same lock as replacement.
type dictionary struct {
	mu     sync.Mutex
	slots  [ring.ChunkSlots]*buf.Frame
	ids    map[*buf.Frame]uint32
	next   int
	ticket uint64
}

func (d *dictionary) clear() {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, f := range d.slots {
		if f != nil {
			f.Release()
			d.slots[i] = nil
		}
	}
	clear(d.ids)
	d.next = 0
}

// offer borrows raw only until send returns. If this is a dictionary miss
// and the encoder no longer has the original, ask the caller to inflate it
// outside the dictionary lock. Another worker may fill the slot meanwhile.
func (cache *chunkCache) offer(c *Conn, f *buf.Frame, raw []byte) (pending mark, needBody bool) {
	routes := c.hub.send.Load()
	if routes == nil {
		return mark{}, false
	}
	lane := ring.PacketLane(c.id, len(routes.lanes))
	d, send := &cache.lanes[lane], routes.lanes[lane]
	d.mu.Lock()
	defer d.mu.Unlock()
	if routes != c.hub.send.Load() {
		return mark{}, false
	}
	id, ok := d.ids[f]
	if !ok {
		if raw == nil {
			return mark{}, true
		}
		if len(raw) < markEvery || len(raw) > ring.MaxChunkBody {
			return mark{}, false
		}
		id = uint32(len(raw))<<8 | uint32(d.next)
	}
	// Charge for the host's retained body even if it compresses extremely well.
	n := c.unmarked + int(id>>8) + packetCost
	charge := int64(max(n, cap(f.B)))
	if !cache.pin(charge) {
		return mark{}, false
	}
	if !ok {
		slot := d.next
		if !send(ring.PacketDefine, id, raw) {
			cache.pinned.Add(-charge)
			return mark{}, false
		}
		if old := d.slots[slot]; old != nil {
			delete(d.ids, old)
			old.Release()
		}
		if d.ids == nil {
			d.ids = make(map[*buf.Frame]uint32, ring.ChunkSlots)
		}
		f.Retain(1)
		d.slots[slot], d.ids[f] = f, id
		d.next = (slot + 1) % (len(d.slots) / len(routes.lanes))
	}
	d.ticket++
	binary.LittleEndian.PutUint32(c.grant[:], id)
	ticket := d.ticket*ring.Threads + uint64(lane)
	binary.LittleEndian.PutUint64(c.grant[4:], ticket)
	if !send(ring.PacketChunk, c.id, c.grant[:]) {
		cache.pinned.Add(-charge)
		return mark{}, false
	}
	// c.mu excludes an echo or a mark until its reference is installed.
	f.Retain(1)
	countGrant()
	return mark{kind: bytesPassed, value: int32(n), ticket: ticket, frame: f}, false
}

func (d *chunkCache) release(f *buf.Frame, n int) {
	d.pinned.Add(-int64(max(n, cap(f.B))))
	f.Release()
}

// QueueChunk takes one complete PLAY chunk. raw, when available, is the
// exact unframed packet that produced f. Neither buffer may be mutated.
func (c *Conn) QueueChunk(f *buf.Frame, raw []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.out.err(); err != nil {
		return err
	}
	if c.way == direct {
		c.out.add(wholeFrames, f.B)
		return nil
	}
	if c.bypassOut(c.hub.play.chunk) {
		countBypass(false, true)
		c.bypassFrames(f.B)
		return nil
	}
	defer c.split.Release()
	if !c.references || c.plain || c.left || c.inject == nil || cap(f.B) > ring.MaxChunkBody {
		return c.queuePackets(f.B)
	}
	pending, needBody := c.hub.chunks.offer(c, f, raw)
	if needBody {
		packet, rest, err := c.split.Next(f.B, c.threshold)
		if err != nil {
			return err
		}
		if len(rest) != 0 {
			return c.queuePackets(f.B)
		}
		raw = packet
		pending, _ = c.hub.chunks.offer(c, f, raw)
	}
	if pending.frame == nil {
		if raw == nil {
			return c.queuePackets(f.B)
		}
		if !c.show(ring.PacketOut, raw, 0) {
			c.out.add(plainPacket, raw)
		}
		return nil
	}
	// Count the full work, not the small reference. Each eligible chunk
	// crosses markEvery, so its normal flow mark doubles as the release.
	c.unmarked = 0
	c.hub.flow.add(c, int(pending.value))
	c.mark(pending)
	return nil
}

// The high bit distinguishes ordinary frames from dictionary references.
// Both ends count PacketFrame records on this connection, so even a
// fragmented packet can be sent straight from the splitter, without
// prepending a header. Never reuse an expired sequence number.
const frameTicket = uint64(1) << 63

func (c *Conn) offerFrame(original, packet []byte) bool {
	if !c.tickets || c.way == direct || c.inject == nil || c.plain || c.left || c.sequence == 1<<31-1 {
		return false
	}
	n := c.unmarked + len(packet) + packetCost
	f := buf.Get(len(original))
	if !c.hub.chunks.pin(int64(max(n, cap(f.B)))) {
		f.Release()
		return false
	}
	f.B = append(f.B, original...)
	if !c.hub.tell(ring.PacketFrame, c.id, packet) {
		c.hub.chunks.release(f, n)
		c.straight()
		return false
	}
	countFrame()
	c.sequence++
	ticket := frameTicket | uint64(c.id)<<31 | uint64(c.sequence)
	c.unmarked = 0
	c.hub.flow.add(c, n)
	c.mark(mark{kind: bytesPassed, value: int32(n), frame: f, ticket: ticket})
	return true
}

// echo is an actual output, not an acknowledgement. A handler can emit
// zero or several copies. A mark ends permission to use the original.
func (c *Conn) echo(body []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.way == direct {
		return nil // a final record may race with Detach
	}
	if len(body) != 8 || len(c.marks) == 0 || c.marks[0].frame == nil || c.marks[0].ticket != binary.LittleEndian.Uint64(body) {
		return errors.New("rawpipe: invalid frame ticket")
	}
	// add copies before releasing the lock. Only the writer encrypts its copy.
	c.out.add(wholeFrames, c.marks[0].frame.B)
	if c.marks[0].ticket&frameTicket == 0 {
		countEcho(len(body))
	} else {
		countFrameEcho()
	}
	return nil
}
