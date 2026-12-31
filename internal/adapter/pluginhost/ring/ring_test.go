package ring

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"runtime"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/platform/shm"
	"github.com/sirin-interact/gopher/internal/platform/spin"
)

// small returns both ends of a ring of the given size and its data.
func small(size int) (*Producer, *Consumer, []byte) {
	words := make([]uint64, size/8)
	e := end{tail: new(atomic.Uint64), head: new(atomic.Uint64), consumer: new(atomic.Uint32), producer: new(atomic.Uint32),
		data: (*byte)(unsafe.Pointer(&words[0])), size: uint64(size)}
	p, c := e.split()
	return p, c, unsafe.Slice(e.data, size)
}

func region(t testing.TB) *Region {
	words := make([]uint64, Size/8+8)
	skip := -uintptr(unsafe.Pointer(&words[0])) / 8 % 8
	r, err := Format(unsafe.Slice((*byte)(unsafe.Pointer(&words[skip])), Size), 0x1122, 7, 5000)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func body(seed uint64, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(seed + uint64(i)*31)
	}
	return b
}

func TestRecordsArriveInOrder(t *testing.T) {
	const records = 10_000
	p, c, _ := small(1 << 12)
	go func() {
		r := rand.New(rand.NewPCG(1, 1))
		for i := range uint32(records) {
			b := body(uint64(i), r.IntN(1<<11-HeaderSize+1))
			for {
				dst, ok, err := p.Reserve(Header{Call, uint8(i), uint16(i), i}, len(b))
				if err != nil {
					t.Error(err)
					return
				}
				if ok {
					copy(dst, b)
					break
				}
				for p.Publish(); !p.Room(len(b)); {
					runtime.Gosched()
				}
			}
			if r.IntN(3) == 0 {
				p.Publish()
			}
		}
		p.Publish()
	}()
	r := rand.New(rand.NewPCG(1, 1))
	for i := uint32(0); i < records; {
		rec, ok, err := c.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			runtime.Gosched()
			continue
		}
		want := body(uint64(i), r.IntN(1<<11-HeaderSize+1))
		r.IntN(3)
		if rec.Header != (Header{Call, uint8(i), uint16(i), i}) || !bytes.Equal(rec.Payload, want) {
			t.Fatalf("record %d: %+v with %d bytes, not %d", i, rec.Header, len(rec.Payload), len(want))
		}
		c.Release()
		i++
	}
}

func TestFullRing(t *testing.T) {
	p, c, _ := small(1 << 10)
	n := 0
	for {
		_, ok, err := p.Reserve(Header{Kind: Oneway}, 100)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		n++
	}
	if n != 1024/120 || p.Room(100) {
		t.Fatal(n, p.Room(100))
	}
	p.Publish()
	p.Arm()
	bells := 0
	for range n {
		if _, ok, err := c.Next(); !ok || err != nil {
			t.Fatal(ok, err)
		}
		if c.Release() {
			bells++
		}
	}
	if bells != 1 || !p.Room(100) {
		t.Fatal(bells, p.Room(100))
	}
	if _, _, err := p.Reserve(Header{Kind: Oneway}, 1<<9); err == nil {
		t.Fatal("a record of more than half the ring was accepted")
	}
}

func TestBells(t *testing.T) {
	p, c, _ := small(1 << 10)
	if p.Publish() {
		t.Fatal("nobody waits")
	}
	c.Arm()
	if !p.Publish() || p.Publish() {
		t.Fatal("exactly one bell is needed")
	}
	c.Arm()
	c.Disarm()
	if p.Publish() {
		t.Fatal("the consumer has stopped waiting")
	}
}

// TestNoBellIsLost lets one side go to sleep at the moment the other one publishes. Either the first notices in its last look or the
// second rings. The memory is mapped, because the race detector treats it differently from the heap.
func TestNoBellIsLost(t *testing.T) {
	if runtime.GOMAXPROCS(0) < 2 {
		t.Skip("needs two CPUs")
	}
	const rounds = 200_000
	mem, err := shm.Create(t.TempDir(), Size)
	if err != nil {
		t.Fatal(err)
	}
	defer mem.Close()
	r, err := Format(mem.Bytes(), 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	p, c := r.Down(MainChannel)
	var round, finished atomic.Int64
	var rung bool
	at := func(v *atomic.Int64, want int64) {
		for i := 1; v.Load() != want; i++ {
			if spin.Pause(1); i%1000 == 0 {
				runtime.Gosched()
			}
		}
	}
	write := func() {
		if _, ok, err := p.Reserve(Header{Kind: Oneway}, Fragment); !ok || err != nil {
			t.Error(ok, err)
		}
	}
	read := func() bool {
		if _, ok, err := c.Next(); !ok || err != nil {
			t.Error(ok, err)
		}
		return c.Release()
	}
	go func() {
		for i := int64(1); i <= rounds; i++ {
			at(&round, i)
			if i%2 == 0 {
				rung = p.Publish()
			} else {
				rung = read()
			}
			finished.Store(i)
		}
	}()
	lost := 0
	for i := int64(1); i <= rounds; i++ {
		var seen bool
		if i%2 == 0 {
			write()
			round.Store(i)
			c.Arm()
			seen = c.Readable()
			at(&finished, i)
			c.Disarm()
			read()
		} else {
			write()
			p.Publish()
			round.Store(i)
			p.Arm()
			seen = p.head.Load() == p.pos
			at(&finished, i)
			p.Disarm()
		}
		if !seen && !rung {
			lost++
		}
	}
	if lost > 0 {
		t.Fatalf("%d bells of %d were lost", lost, rounds)
	}
}

func TestCorruptControl(t *testing.T) {
	for _, tail := range []uint64{4, 1<<10 + 8, ^uint64(0) - 7} {
		_, c, _ := small(1 << 10)
		c.tail.Store(tail)
		if _, _, err := c.Next(); !errors.Is(err, ErrCorrupt) {
			t.Errorf("tail %d: %v", tail, err)
		}
	}
	for _, head := range []uint64{4, 968, ^uint64(0) - 1023} {
		p, _, _ := small(1 << 10)
		for range 8 {
			p.Reserve(Header{Kind: Oneway}, 100)
		}
		p.head.Store(head)
		if _, _, err := p.Reserve(Header{Kind: Oneway}, 200); !errors.Is(err, ErrCorrupt) {
			t.Errorf("head %d: %v", head, err)
		}
	}
}

// FuzzConsumer lets the peer write anything. The consumer must stop with an error or stay inside the published bytes.
func FuzzConsumer(f *testing.F) {
	good := binary.LittleEndian.AppendUint64(nil, Header{Kind: Call}.word(8))
	f.Add(append(good, make([]byte, 16)...), uint16(24), uint16(0))
	f.Add(binary.LittleEndian.AppendUint64(nil, Header{Kind: Pad}.word(256)), uint16(256), uint16(0))
	f.Add(binary.LittleEndian.AppendUint64(nil, Header{Kind: Pad}.word(0)), uint16(8), uint16(0))
	f.Fuzz(func(t *testing.T, data []byte, tail, start uint16) {
		p, c, mem := small(256)
		c.pos = uint64(start) &^ 7
		c.seen, c.freed = c.pos, c.pos
		p.pos = c.pos
		copy(mem, data)
		c.tail.Store(c.pos + uint64(tail))
		seen := 0
		for {
			rec, ok, err := c.Next()
			if err != nil || !ok {
				break
			}
			if seen += int(space(len(rec.Payload))); seen > len(mem) {
				t.Fatal("more bytes than the ring has")
			}
			if len(rec.Payload) > 0 {
				first, last := &rec.Payload[0], &rec.Payload[len(rec.Payload)-1]
				if uintptr(unsafe.Pointer(first)) < uintptr(unsafe.Pointer(&mem[0])) || uintptr(unsafe.Pointer(last)) > uintptr(unsafe.Pointer(&mem[len(mem)-1])) {
					t.Fatal("payload outside of the ring")
				}
			}
			c.Release()
		}
	})
}

func TestRegion(t *testing.T) {
	r := region(t)
	if *at[uint64](r, OffMagic) != Magic || *at[uint64](r, OffSchema) != 0x1122 || *at[uint64](r, OffSize) != Size {
		t.Fatal("superblock")
	}
	last := uint64(OffData)
	for c := range Channels {
		for _, up := range []bool{false, true} {
			e := r.end(c, up)
			if off := uint64(uintptr(unsafe.Pointer(e.data)) - uintptr(r.base)); off != last {
				t.Fatalf("channel %d up %v starts at %#x, not %#x", c, up, off, last)
			}
			last += e.size
		}
	}
	if last != Size {
		t.Fatalf("rings end at %#x, the region at %#x", last, Size)
	}
	for _, kind := range []uint16{0, 1, 31, 32, 2047} {
		r.SetWanted(kind, true)
		if !r.Wanted(kind) || r.Wanted(kind+1) && kind != 0 && kind != 31 {
			t.Fatal(kind)
		}
	}
	r.SetWanted(32, false)
	if r.Wanted(32) || !r.Wanted(31) || r.Wanted(2048) || r.Wanted(65535) {
		t.Fatal("bitmap")
	}
	if a, b := r.Touch(5), r.Touch(5); a != 1 || b != 2 || r.Touch(4096+6) != 1 {
		t.Fatal(a, b)
	}
	if _, err := Format(make([]byte, 100), 0, 0, 0); err == nil {
		t.Fatal("too small a region was accepted")
	}
}

func TestWorldCountRows(t *testing.T) {
	r := region(t)
	if OffWorldCounts%8 != 0 || OffWorldCounts < OffWanted+WantedBits/8 || OffWorldCounts+WorldSlots*8 > OffControls {
		t.Fatal("invalid world count positions")
	}
	first := at[atomic.Uint64](r, OffWorldCounts)
	last := at[atomic.Uint64](r, OffWorldCounts+(WorldSlots-1)*8)
	if first.Load() != 0 || last.Load() != 0 {
		t.Fatal("reported a world before it opened")
	}
	r.PublishWorldCounts(0, 0, 0)
	r.PublishWorldCounts(WorldSlots-1, 2, 3)
	r.PublishWorldCounts(WorldSlots, 8, 9)
	r.PublishWorldCounts(-1, 8, 9)
	if first.Load() != 1 || last.Load() != 2<<32+4 {
		t.Fatal("the rows overlap")
	}
	r.PublishWorldCounts(0, 3, 1<<31-1)
	if first.Load() != 3<<32+1<<31 {
		t.Fatal("chunk count overflow")
	}
	r.PublishWorldCounts(0, -1, -1)
	if first.Load() != 0 {
		t.Fatal("the row survived its world")
	}
}

func TestWorldListsFollowEvenCollidingPlayers(t *testing.T) {
	r := region(t)
	if OffRoster%8 != 0 || OffRoster < OffHeartbeat+8 || OffRoster+8 > OffThreads {
		t.Fatal("invalid roster position")
	}
	rev := at[atomic.Uint64](r, OffRoster)
	if rev.Load() != 0 {
		t.Fatal("an unreported roster has a revision")
	}
	r.PublishPlayerWorld(1, 0)
	if rev.Load() != 1 {
		t.Fatal("the first player did not start a roster")
	}
	r.PublishLatency(1, 12)
	if rev.Load() != 1 {
		t.Fatal("a ping must not change a list")
	}
	r.PublishPlayerWorld(1+PlayerSlots, 2)
	r.PublishPlayerWorld(1, -1)
	if rev.Load() != 3 {
		t.Fatal("a late departure must change the list, too")
	}
	r.PublishPlayerWorld(1+PlayerSlots, -1)
	r.PublishPlayerWorld(1+PlayerSlots, 3)
	if rev.Load() != 5 {
		t.Fatal("no new list after a transfer")
	}
}

func TestInventoryCounters(t *testing.T) {
	r := region(t)
	if OffShelves < OffAttributes+PlayerSlots*8 || OffShelves%8 != 0 || OffShelves+ShelfSlots*8 > OffData {
		t.Fatal("invalid inventory counters")
	}
	for i := int32(1); i <= ShelfSlots; i++ {
		row := at[atomic.Uint64](r, OffShelves+uintptr(i%ShelfSlots)*8)
		if row.Load() != 0 {
			t.Fatalf("initial count for %d", i)
		}
		r.TouchShelf(i)
		r.TouchShelf(i + ShelfSlots)
		r.TouchShelf(i)
		if row.Load() != 3 {
			t.Fatalf("missed change for %d", i)
		}
	}
	r.TouchShelf(0)
	r.TouchShelf(-1)
	if at[atomic.Uint64](r, OffShelves).Load() != 3 {
		t.Fatal("changed an unrelated count")
	}
}

func TestPlayerSlotsAreTaggedAndSeparate(t *testing.T) {
	r := region(t)
	if OffLatencies < OffSections+Sections*4 || OffLatencies%8 != 0 || OffLatencies+PlayerSlots*8 > OffPlayerWorlds ||
		OffPlayerWorlds%8 != 0 || OffPlayerWorlds+PlayerSlots*8 > OffInventories ||
		OffInventories%8 != 0 || OffInventories+PlayerSlots*8 > OffInputs ||
		OffInputs%8 != 0 || OffInputs+PlayerSlots*8 > OffAttributes ||
		OffAttributes%8 != 0 || OffAttributes+PlayerSlots*8 > OffData {
		t.Fatal("invalid player regions")
	}
	for id := int32(1); id <= PlayerSlots; id++ {
		r.PublishLatency(id, id+42)
		r.PublishPlayerWorld(id, id-1)
		r.PublishInventory(id, id+8)
		r.PublishInput(id, id&127, 8)
		r.PublishAttributes(id, id+7)
	}
	for id := int32(1); id <= PlayerSlots; id++ {
		offset := uintptr(id%PlayerSlots) * 8
		ping := at[atomic.Uint64](r, OffLatencies+offset)
		level := at[atomic.Uint64](r, OffPlayerWorlds+offset)
		inv := at[atomic.Uint64](r, OffInventories+offset)
		input := at[atomic.Uint64](r, OffInputs+offset)
		attrs := at[atomic.Uint64](r, OffAttributes+offset)
		if ping.Load() != uint64(id)<<32|uint64(id+42) || level.Load() != uint64(id)<<32|uint64(id-1) ||
			inv.Load() != uint64(id)<<32|uint64(id+8) || input.Load() != uint64(id)<<32|uint64(id&127)|9<<8 ||
			attrs.Load() != uint64(id)<<32|uint64(id+7) {
			t.Fatalf("bad initial values for %d", id)
		}
		next := id + PlayerSlots
		r.PublishLatency(next, 0)
		r.PublishPlayerWorld(next, 1)
		r.PublishInventory(next, 2)
		r.PublishInput(next, 0, -1)
		r.PublishAttributes(next, 3)
		r.PublishAttributes(id, -1)
		r.PublishInput(id, -1, -1)
		r.PublishInventory(id, -1)
		r.PublishLatency(id, -1)
		r.PublishPlayerWorld(id, -1)
		if ping.Load() != uint64(next)<<32 || level.Load() != uint64(next)<<32|1 ||
			inv.Load() != uint64(next)<<32|2 || input.Load() != uint64(next)<<32 || attrs.Load() != uint64(next)<<32|3 {
			t.Fatalf("wrong session removed %d", next)
		}
		r.PublishLatency(next, -1)
		r.PublishPlayerWorld(next, -1)
		r.PublishInventory(next, -1)
		r.PublishInput(next, -1, -1)
		r.PublishAttributes(next, -1)
		if ping.Load() != 0 || level.Load() != 0 || inv.Load() != 0 || input.Load() != 0 || attrs.Load() != 0 {
			t.Fatalf("entry survived disconnect %d", next)
		}
	}
}

func TestSectionSlotsOfNeighboursDiffer(t *testing.T) {
	seen := map[uint32]bool{}
	for x := int32(-8); x < 8; x++ {
		for z := int32(100); z < 116; z++ {
			for y := int32(-4); y < 12; y++ {
				s := SectionSlot(3, x, y, z)
				if s >= Sections || seen[s] {
					t.Fatal("collision at", x, y, z)
				}
				seen[s] = true
			}
		}
	}
	if SectionSlot(0, 1, 1, 1) == SectionSlot(1, 1, 1, 1) {
		t.Fatal("worlds are not told apart")
	}
}

func TestHotPathsDoNotAllocate(t *testing.T) {
	p, c, _ := small(1 << 12)
	r := region(t)
	if n := testing.AllocsPerRun(1000, func() {
		p.Reserve(Header{Kind: Call}, 32)
		p.Publish()
		c.Next()
		c.Release()
		r.Wanted(5)
		r.Touch(SectionSlot(0, 1, 2, 3))
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkRecord(b *testing.B) {
	p, c, _ := small(1 << 16)
	b.ReportAllocs()
	for b.Loop() {
		dst, _, _ := p.Reserve(Header{Kind: Call}, 32)
		dst[0] = 1
		p.Publish()
		c.Next()
		c.Release()
	}
}

func BenchmarkTouch(b *testing.B) {
	r := region(b)
	for b.Loop() {
		r.Touch(SectionSlot(0, 1, 2, 3))
	}
}
