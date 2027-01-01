package frame

import (
	"bytes"
	"hash/maphash"
	"sync/atomic"
)

// One table belongs to one compression level. Only frames that actually
// require zlib use it. The threshold then has no effect on their bytes.
// Retained payload is bounded by 256*8 KiB + 16*128 KiB per table.
type compressedFrames struct {
	ids   *PacketIndex
	seed  maphash.Seed
	small [256]frameSlot
	large [16]frameSlot
}

type frameSlot struct {
	candidate atomic.Uint64
	ready     atomic.Pointer[compressedFrame]
}

type compressedFrame struct {
	packet, frame []byte
}

func newCompressedFrames() *compressedFrames {
	return &compressedFrames{seed: maphash.MakeSeed()}
}

// The first sighting only leaves a fingerprint. A second one admits a
// replacement, so a stream of unique updates does not evict the hot set.
// Fingerprints determine admission only. Even an exact hash collision
// cannot substitute a different packet. Concurrent misses may do extra work.
func (c *compressedFrames) lookup(packet []byte) ([]byte, *frameSlot) {
	if len(packet) == 0 || len(packet) > 64<<10 {
		return nil, nil
	}
	key := maphash.Bytes(c.seed, packet)
	slot := &c.small[key%uint64(len(c.small))]
	if len(packet) > 4<<10 {
		slot = &c.large[key%uint64(len(c.large))]
	}
	if hit := slot.ready.Load(); hit != nil && bytes.Equal(hit.packet, packet) {
		return hit.frame, nil
	}
	if slot.candidate.Swap(key) != key {
		return nil, nil
	}
	return nil, slot
}

func (s *frameSlot) remember(packet, frame []byte) {
	limit := 8 << 10
	if len(packet) > 4<<10 {
		limit = 128 << 10
	}
	if len(packet)+len(frame) > limit {
		return
	}
	// packet is already private. The caller may encrypt its output in place.
	s.ready.Store(&compressedFrame{packet, bytes.Clone(frame)})
}
