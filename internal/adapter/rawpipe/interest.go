package rawpipe

import (
	"encoding/binary"
	"errors"
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
)

type packetSet [ring.PacketIDs / 64]uint64

func (s *packetSet) has(id int32) bool {
	return uint32(id) >= ring.PacketIDs || s[id/64]>>(id%64)&1 != 0
}

func (s *packetSet) lacks(below int32) bool {
	for i := range min(below, ring.PacketIDs) {
		if !s.has(i) {
			return true
		}
	}
	return false
}

type playIDs struct {
	in, out                 int32
	delimiter, leave, chunk int32
	required                packetSet
}

// ConfigurePlay uses the running server's own tables, never protocol IDs
// compiled into a plugin. Called once before accepting any connections.
func (h *Hub) ConfigurePlay(in, out []string) {
	p := &h.play
	*p = playIDs{}
	p.in, p.out = int32(len(in)), int32(len(out))
	p.delimiter = int32(slices.Index(out, "bundle_delimiter"))
	p.leave = int32(slices.Index(out, "start_configuration"))
	p.chunk = int32(slices.Index(out, "level_chunk_with_light"))
	// Menus and unknown-entity clicks can become active without installing
	// a new channel handler. The host must also follow phase transitions, and
	// only the game's own codec refuses made-up items with impossible values.
	for i, name := range in {
		switch name {
		case "configuration_acknowledged", "interact", "attack", "container_click", "container_close",
			"container_button_click", "rename_item", "container_slot_state_changed", "set_creative_mode_slot":
			if i < ring.PacketIDs {
				p.required[i/64] |= 1 << (i % 64)
			}
		}
	}
}

type interest struct {
	epoch, pipeline uint64
	in, out         packetSet
	skipIn, skipOut bool // whether anything may skip the host
}

func (c *Conn) subscribe(body []byte) error {
	if len(body) != 16+2*ring.PacketIDs/8 {
		return errors.New("rawpipe: invalid packet interest")
	}
	w := &interest{epoch: binary.LittleEndian.Uint64(body), pipeline: binary.LittleEndian.Uint64(body[8:])}
	body = body[16:]
	for _, direction := range []*packetSet{&w.in, &w.out} {
		for i := range direction {
			direction[i] = binary.LittleEndian.Uint64(body)
			body = body[8:]
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.way != diverted || c.inject == nil || c.left || c.plain || c.switching || c.hub.send.Load() == nil {
		return nil
	}
	w.skipIn, w.skipOut = w.in.lacks(c.hub.play.in), w.out.lacks(c.hub.play.out)
	c.interest = w
	if w.skipOut {
		c.hub.index.Enable()
	}
	c.pursue()
	return nil
}

// The slot and global epoch are invalidated before a handler or listener
// changes, even if the packet worker has not reached its refresh task yet.
// A task that still waits for the worker may be such a change. Look at the
// tasks first, because one that has just ended has raised the versions.
// Detach clears the route and takes c.mu before the mapping can go away.
func (c *Conn) current() bool {
	w, r := c.interest, c.hub.send.Load()
	return w != nil && r != nil && r.region != nil && !r.region.PacketTasks(ring.PacketLane(c.id, len(r.lanes))) &&
		r.region.Subscribed(c.id, w.epoch, w.pipeline)
}

// heard reports whether plugins are through with all packets up to a mark.
func (c *Conn) heard(serial uint32) bool {
	return int32(serial-c.serial)+int32(len(c.marks)) <= 0
}

// A listener may begin to look at the packets right behind the one that it
// gets, so those have to follow it. pursue finds out when it is done.
func (c *Conn) pursue() {
	w := c.interest
	if w != nil && c.unmarked != 0 && len(c.marks) == 0 && (w.skipIn && !c.heard(c.shownIn) || w.skipOut && !c.heard(c.shownOut)) && c.current() {
		c.fence()
	}
}

func (c *Conn) bypassIn(packet []byte) bool {
	if c.interest == nil || c.plain || c.left || c.switching {
		return false
	}
	id := frame.PacketID(packet)
	return id < c.hub.play.in && !c.hub.play.required.has(id) && !c.interest.in.has(id) && c.heard(c.shownIn) && c.current()
}

// Even when the subscription changes in the middle of a batch, every
// bundle seen by the host must include both delimiters and all its members.
func (c *Conn) bypassOut(id int32) bool {
	if c.inject == nil || c.plain || c.left || c.switching {
		return false
	}
	p := &c.hub.play
	if id < 0 || id >= p.out || p.delimiter < 0 || p.leave < 0 {
		return false
	}
	switch id {
	case p.delimiter:
		c.bundle = !c.bundle
		return false
	case p.leave:
		c.switching = true
		c.interest = nil
		return false
	}
	return !c.bundle && c.interest != nil && !c.interest.out.has(id) && c.heard(c.shownOut) && c.current()
}

// A packet the worker never sees must still wait for earlier output. Reuse
// an outstanding mark whenever possible. A pending external write may have
// arrived after that mark, in which case we need a new FIFO barrier.
func (c *Conn) fence() *mark {
	r := c.hub.send.Load()
	if c.unmarked != 0 || r != nil && r.region != nil && r.region.PacketBusy(ring.PacketLane(c.id, len(r.lanes))) {
		n := max(c.unmarked, packetCost) // charge even a barrier with no earlier body
		c.unmarked = 0
		c.hub.flow.add(c, n)
		c.mark(mark{kind: bytesPassed, value: int32(n)})
	}
	if len(c.marks) == 0 {
		return nil
	}
	return &c.marks[len(c.marks)-1]
}

func (c *Conn) bypassFrames(frames []byte) {
	m := c.fence()
	if m == nil {
		c.out.add(wholeFrames, frames)
		return
	}
	if c.held+len(frames)+len(c.marks)*packetCost > maxQueued {
		c.out.fail(errSlow)
		return
	}
	m.out = append(m.out, frames...)
	c.held += len(frames)
	c.hub.flow.add(c, len(frames))
}

// The client reader has already inflated the packet for the game's decoder.
// Keep the game's normal uncompressed framing when it must wait for a mark.
func (c *Conn) holdInput(packet []byte, reserved int) bool {
	m := c.fence()
	if m == nil {
		return false
	}
	before := len(m.in)
	m.in = appendInput(m.in, packet, c.threshold)
	n := len(m.in) - before
	c.held += n
	c.hub.flow.add(c, n-reserved)
	return true
}

func (c *Conn) releaseHeld(m mark) {
	n := len(m.in) + len(m.out)
	if n == 0 {
		return
	}
	if len(m.out) > 0 {
		c.out.add(wholeFrames, m.out)
	}
	if len(m.in) > 0 {
		if err := c.in.put(false, func(to []byte) ([]byte, error) {
			return append(to, m.in...), nil
		}); errors.Is(err, errFlood) {
			c.fail(err)
		}
	}
	c.held -= n
	c.hub.flow.add(c, -n)
}
