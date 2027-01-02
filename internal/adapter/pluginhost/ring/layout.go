// Package ring implements the shared memory between the core and the plugin host.
package ring

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	Magic   = 0x3142524548504f47 // "GOPHERB1"
	Version = 9

	OffMagic    = 0x00
	OffVersion  = 0x08
	OffChannels = 0x0c
	OffSize     = 0x10
	OffSchema   = 0x18
	OffSession  = 0x20
	OffSpin     = 0x28 // u32 nanoseconds, how long the host may spin

	OffPacketLanes = 0x2c  // u32, number of packet channels the host will open
	OffPacketEpoch = 0x30  // u64, changes before a plugin edits its global subscriptions
	OffTable       = 0x500 // behind the event bitmap
	TableStride    = 0x20
	// Offsets inside one entry of the channel table. "Down" is core to host.
	TableControl  = 0x00
	TableDownLog2 = 0x04 // u8
	TableUpLog2   = 0x05 // u8
	TableDown     = 0x08
	TableUp       = 0x10
	TableFragment = 0x18

	OffPlugin    = 0x100 // u32, 0 is none, otherwise 1 + index in the list returned by load
	OffEvent     = 0x104 // u32, event number, or CallFlag + call number
	OffSince     = 0x108 // u64, changes whenever another handler starts
	OffDepth     = 0x110 // u32
	OffHeartbeat = 0x118 // u64
	OffRoster    = 0x180 // u64, revision of the players in each world

	// The host counts what each of its threads for the packets of players has got to do, and what it is done with.
	OffThreads   = 0x200
	Threads      = 8
	ThreadStride = 0x40
	ThreadGiven  = 0x00 // u32
	ThreadDone   = 0x04 // u32
	ThreadTasks  = 0x08 // u32, external work queued for this packet worker

	OffWanted  = 0x400
	WantedBits = 2048

	OffWorldCounts = 0x800 // one pair of 32-bit counts for each small world id
	WorldSlots     = 256

	OffControls   = 0x1000
	ControlStride = 0x200
	CtlTail       = 0x000
	CtlIssued     = 0x008 // packet lane: whole messages accepted, including backlog
	CtlHead       = 0x080
	CtlConsumer   = 0x100 // consumer waiting
	CtlProducer   = 0x180 // producer waiting

	OffSections  = 0x4000
	Sections     = 4096
	SectionMix   = 0x9e3779b1
	SectionShift = 20

	PlayerSlots     = 4096
	OffLatencies    = OffSections + Sections*4
	OffPlayerWorlds = OffLatencies + PlayerSlots*8

	OffInventories = OffPlayerWorlds + PlayerSlots*8

	OffInputs     = OffInventories + PlayerSlots*8
	OffAttributes = OffInputs + PlayerSlots*8
	OffPipelines  = OffAttributes + PlayerSlots*8
	OffData       = OffPipelines + PlayerSlots*8

	PacketIDs = 256 // PLAY packet IDs per direction, others always go to the host

	// CallFlag marks a call instead of an event in the status block.
	CallFlag = 1 << 16

	// Fragment is the most payload bytes one record carries.
	Fragment = 16 << 10

	// Chunk definitions are local to one host. The low byte of the ID selects a slot.
	ChunkSlots   = 64
	MaxChunkBody = 128 << 10
)

// Channel numbers.
const (
	MainChannel = iota
	AsyncChannel
	PacketChannel // first of up to Threads packet lanes, opened only when needed
	Channels      = PacketChannel + Threads
)

const packetLog2 = 20

var capacities = func() (c [Channels][2]int) {
	c[MainChannel], c[AsyncChannel] = [2]int{20, 20}, [2]int{20, 22}
	for i := PacketChannel; i < Channels; i++ {
		c[i] = [2]int{packetLog2, packetLog2}
	}
	return c
}()

const (
	OffPackets = OffData + 3<<20 + 1<<22 // the rings of the packet lanes, one lane behind the other
	LaneSize   = 2 << packetLog2

	// Size is the number of bytes of a region. Unused lanes never touch their pages.
	Size = OffPackets + Threads*LaneSize
)

// PacketLane maps the entire lifetime of a connection to one worker.
func PacketLane(connection uint32, lanes int) int { return int(connection % uint32(lanes)) }

// PacketAnswer flags.
const (
	AnswerDivert = 1 << iota
	AnswerChunks
	AnswerFrames
)

// Methods of the records in the packet channel. They are one-way, and use the connection number as ID except for PacketDefine.
const (
	PacketOpen     = 1 + iota // down: somebody connects, payload: his address
	PacketAnswer              // up: u8, Answer flags
	PacketIn                  // from the client: down before the plugins, up after them
	PacketOut                 // to the client: down before the plugins, up after them
	PacketInject              // up: from a plugin that has not seen what the server sent before, so it goes behind that
	PacketMark                // comes back when everything before it has passed
	PacketDivert              // up: from now on plugins want to see this connection
	PacketPlaying             // down: the login is over, payload: uuid of the player
	PacketClose               // either side ends the connection. Up: the handlers of the plugins are gone
	PacketAdmit               // up: a plugin vouches for a player, payload: his profile and address. The packet with his name comes next
	PacketDefine              // down: ID = length << 8 | slot, payload = one unframed chunk
	PacketChunk               // down: u32 definition ID, u64 grant, immediately followed on this connection by a mark
	PacketEcho                // up: u64 grant, one unchanged output before the mark
	PacketFrame               // down: compressed frame offered as a plain packet, ticket by order
	PacketInterest            // up: the PLAY packets needed by the handlers of a connection
)

var errAlign = errors.New("ring: memory is not aligned")

// Region is one formatted block of shared memory. Its memory must outlive every use of it.
type Region struct{ base unsafe.Pointer }

// Format writes the superblock into mem, which must be zero and at least Size bytes long.
func Format(mem []byte, schema, session uint64, spin time.Duration) (*Region, error) {
	if len(mem) < Size {
		return nil, fmt.Errorf("ring: %d bytes are too few, %d are needed", len(mem), Size)
	}
	r := &Region{unsafe.Pointer(&mem[0])}
	if uintptr(r.base)%64 != 0 {
		return nil, errAlign
	}
	*at[uint32](r, OffVersion) = Version
	*at[uint32](r, OffChannels) = Channels
	*at[uint64](r, OffSize) = Size
	*at[uint64](r, OffSchema) = schema
	*at[uint64](r, OffSession) = session
	*at[uint32](r, OffSpin) = uint32(spin)
	data := uint64(OffData)
	for i, c := range capacities {
		e := OffTable + uintptr(i)*TableStride
		*at[uint32](r, e+TableControl) = uint32(OffControls + 2*i*ControlStride)
		*at[uint8](r, e+TableDownLog2) = uint8(c[0])
		*at[uint8](r, e+TableUpLog2) = uint8(c[1])
		*at[uint64](r, e+TableDown) = data
		data += 1 << c[0]
		*at[uint64](r, e+TableUp) = data
		data += 1 << c[1]
		*at[uint32](r, e+TableFragment) = Fragment
	}
	at[atomic.Uint64](r, OffMagic).Store(Magic)
	return r, nil
}

func at[T any](r *Region, off uintptr) *T { return (*T)(unsafe.Add(r.base, off)) }

// end returns control block, data and capacity of one direction of a channel.
func (r *Region) end(channel int, up bool) end {
	e := OffTable + uintptr(channel)*TableStride
	control, data, log2 := uintptr(OffControls+2*channel*ControlStride), *at[uint64](r, e+TableDown), capacities[channel][0]
	if up {
		control, data, log2 = control+ControlStride, *at[uint64](r, e+TableUp), capacities[channel][1]
	}
	return end{
		tail:     at[atomic.Uint64](r, control+CtlTail),
		issued:   at[atomic.Uint64](r, control+CtlIssued),
		head:     at[atomic.Uint64](r, control+CtlHead),
		consumer: at[atomic.Uint32](r, control+CtlConsumer),
		producer: at[atomic.Uint32](r, control+CtlProducer),
		data:     at[byte](r, uintptr(data)),
		size:     1 << log2,
	}
}

// Down returns the ends of the ring that carries records from the core to the host, Up those of the other one.
func (r *Region) Down(channel int) (*Producer, *Consumer) { return r.end(channel, false).split() }
func (r *Region) Up(channel int) (*Producer, *Consumer)   { return r.end(channel, true).split() }

// PacketLanes is published before the first packet doorbell connects.
func (r *Region) PacketLanes() int { return int(at[atomic.Uint32](r, OffPacketLanes).Load()) }

// Subscribed rejects stale interest records, even if the worker is behind.
// A slot collision can only disable a fast path, never enable one.
func (r *Region) Subscribed(connection uint32, epoch, pipeline uint64) bool {
	return at[atomic.Uint64](r, OffPacketEpoch).Load() == epoch &&
		at[atomic.Uint64](r, OffPipelines+uintptr(connection%PlayerSlots)*8).Load() == pipeline
}

// PacketTasks reports whether external tasks wait for their turn on the worker.
func (r *Region) PacketTasks(lane int) bool {
	return at[atomic.Uint32](r, OffThreads+uintptr(lane)*ThreadStride+ThreadTasks).Load() != 0
}

// PacketBusy covers both an external task waiting for its turn on the
// worker and its replies that have not reached the core yet.
func (r *Region) PacketBusy(lane int) bool {
	off := uintptr(OffControls + (2*(PacketChannel+lane)+1)*ControlStride)
	return r.PacketTasks(lane) ||
		at[atomic.Uint64](r, off+CtlHead).Load() != at[atomic.Uint64](r, off+CtlTail).Load()
}

// Wanted reports whether the host has a handler for an event.
func (r *Region) Wanted(kind uint16) bool {
	return kind < WantedBits && at[atomic.Uint32](r, OffWanted+uintptr(kind>>5)*4).Load()>>(kind&31)&1 != 0
}

// SetWanted is the host's side of Wanted.
func (r *Region) SetWanted(kind uint16, on bool) {
	if kind >= WantedBits {
		return
	}
	word, bit := at[atomic.Uint32](r, OffWanted+uintptr(kind>>5)*4), uint32(1)<<(kind&31)
	if on {
		word.Or(bit)
	} else {
		word.And(^bit)
	}
}

// Touch counts a change of a section and returns the new value of its counter.
func (r *Region) Touch(slot uint32) uint32 {
	return at[atomic.Uint32](r, OffSections+uintptr(slot%Sections)*4).Add(1)
}

// PublishWorldCounts writes both sizes in a single word. Add one to
// distinguish an empty world from a world that has not reported yet.
// Large world ids use the ordinary call instead of sharing a row.
func (r *Region) PublishWorldCounts(world, entities, chunks int32) {
	if uint32(world) >= WorldSlots {
		return
	}
	var value uint64
	if entities >= 0 && chunks >= 0 {
		value = (uint64(entities)<<32 | uint64(chunks)) + 1
	}
	at[atomic.Uint64](r, OffWorldCounts+uintptr(world)*8).Store(value)
}

// PublishLatency reports a keep-alive measurement from the connection.
func (r *Region) PublishLatency(id, millis int32) {
	r.publishPlayer(OffLatencies, id, millis)
}

// PublishPlayerWorld follows the session's level, including a change during a callback.
func (r *Region) PublishPlayerWorld(id, world int32) {
	r.publishPlayer(OffPlayerWorlds, id, world)
	// A player whose row was replaced still changes the list on departure.
	at[atomic.Uint64](r, OffRoster).Add(1)
}

// PublishInventory identifies the content of the slots held by this player.
func (r *Region) PublishInventory(id, revision int32) {
	r.publishPlayer(OffInventories, id, revision)
}

// PublishAttributes identifies the player's base values and modifiers.
func (r *Region) PublishAttributes(id, revision int32) {
	r.publishPlayer(OffAttributes, id, revision)
}

// PublishInput keeps the keys in the low byte and slot + 1 in the
// next byte. Until the player's inventory arrives, the second byte is zero.
func (r *Region) PublishInput(id, keys, held int32) {
	if keys >= 0 {
		keys |= (held + 1) << 8
	}
	r.publishPlayer(OffInputs, id, keys)
}

// The id and value must be visible as a single change. A collision sends the
// reader through the normal port. A late departure must not evict a newer row.
func (r *Region) publishPlayer(base uintptr, id, value int32) {
	if id <= 0 {
		return
	}
	row := at[atomic.Uint64](r, base+uintptr(id%PlayerSlots)*8)
	if value < 0 {
		if old := row.Load(); int32(old>>32) == id {
			row.CompareAndSwap(old, 0)
		}
		return
	}
	row.Store(uint64(id)<<32 | uint64(value))
}

// SectionSlot maps a section to its counter. Neighbours within 16 sections never share one.
func SectionSlot(world, x, y, z int32) uint32 {
	mix := uint32(world) * SectionMix >> SectionShift
	return (uint32(x&15) | uint32(z&15)<<4 | uint32(y&15)<<8) ^ mix
}

// Thread returns how much a thread for the packets of players has done, and whether more waits for it.
func (r *Region) Thread(i int) (done uint32, waits bool) {
	e := OffThreads + uintptr(i)*ThreadStride
	done = at[atomic.Uint32](r, e+ThreadDone).Load()
	return done, done != at[atomic.Uint32](r, e+ThreadGiven).Load()
}

// SetThread is the host's side of Thread.
func (r *Region) SetThread(i int, given, done uint32) {
	e := OffThreads + uintptr(i)*ThreadStride
	at[atomic.Uint32](r, e+ThreadGiven).Store(given)
	at[atomic.Uint32](r, e+ThreadDone).Store(done)
}

// Status is what the server thread of the host is doing.
type Status struct {
	Plugin, Event uint32
	Since         uint64
	Depth         uint32
	Heartbeat     uint64
}

func (r *Region) Status() Status {
	return Status{
		Plugin:    at[atomic.Uint32](r, OffPlugin).Load(),
		Event:     at[atomic.Uint32](r, OffEvent).Load(),
		Since:     at[atomic.Uint64](r, OffSince).Load(),
		Depth:     at[atomic.Uint32](r, OffDepth).Load(),
		Heartbeat: at[atomic.Uint64](r, OffHeartbeat).Load(),
	}
}
