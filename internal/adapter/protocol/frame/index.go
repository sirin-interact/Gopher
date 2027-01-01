package frame

import (
	"bytes"
	"encoding/binary"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

// PacketIndex carries PLAY IDs across batching, slicing, and fan-out without
// changing the wire format. An index belongs to one server. Nothing is
// allocated or recorded until a host actually requests selective delivery.
type PacketIndex struct {
	table atomic.Pointer[packetTable]
}

type packetTable struct {
	small [512]packetEntry // 2 MiB
	large [32]packetEntry  // 4 MiB
}

type packetEntry struct {
	mu    sync.RWMutex
	bytes []byte
	id    int32
	size  int
}

// TrackPackets sets the index before any encoder starts work.
func (e *Encoder) TrackPackets(ids *PacketIndex) { e.reuse.ids = ids }

// TrackPackets sets the index before any worker starts work.
func (f *Framer) TrackPackets(ids *PacketIndex) { f.reuse.ids = ids }

// Enable starts recording. A concurrent encoder may miss an entry.
func (i *PacketIndex) Enable() {
	if i.table.Load() == nil {
		i.table.CompareAndSwap(nil, new(packetTable))
	}
}

// Disable drops all retained frames when the plugin host leaves.
func (i *PacketIndex) Disable() { i.table.Store(nil) }

func (t *packetTable) entry(b []byte) *packetEntry {
	if t == nil || len(b) < 4 || len(b) > 128<<10 {
		return nil
	}
	// The last four bytes of a zlib stream choose a slot. Only a full
	// comparison of the actual frame can authorize bypassing a handler.
	key := (binary.LittleEndian.Uint32(b[len(b)-4:]) ^ uint32(len(b))) * 0x9e3779b1
	if len(b) <= 4<<10 {
		return &t.small[key>>23]
	}
	return &t.large[key>>27]
}

// PacketID returns -1 for a missing or malformed packet ID.
func PacketID(packet []byte) int32 {
	if len(packet) > 0 && packet[0] < 128 {
		return int32(packet[0])
	}
	r := wire.NewReader(packet)
	id := r.VarInt()
	if r.Err() != nil || id < 0 || len(packet)-len(r.Rest()) != wire.VarIntSize(id) {
		return -1
	}
	return id
}

func (t *packetTable) remember(b []byte, id int32, size int) {
	e := t.entry(b)
	if e == nil || id < 0 {
		return
	}
	e.mu.Lock()
	if !bytes.Equal(e.bytes, b) {
		if cap(e.bytes) < len(b) {
			e.bytes = make([]byte, len(b))
		}
		e.bytes = e.bytes[:len(b)]
		copy(e.bytes, b)
		e.id, e.size = id, size
	}
	e.mu.Unlock()
}

// Lookup accepts only a complete compressed frame produced by this server
// and valid at this compression threshold. A miss takes the normal decoder.
func (i *PacketIndex) Lookup(b []byte, threshold int) int32 {
	e := i.table.Load().entry(b)
	if e == nil {
		return -1
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.size >= threshold && bytes.Equal(e.bytes, b) {
		return e.id
	}
	return -1
}
