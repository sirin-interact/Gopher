package offheap

import (
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/world"
)

type testArena = Arena[world.Class, world.Ref]

var _ world.Slots = (*testArena)(nil)

// shareAll makes the tests use memory that another process can read.
var shareAll bool

const testFront = 3*SlabSize - 100

func open(limit int64, resized func(int64)) (*testArena, error) {
	if shareAll {
		return NewShared[world.Class, world.Ref](limit, testFront, resized)
	}
	return New[world.Class, world.Ref](limit, resized)
}

func newArena(t testing.TB, slabs int64) *testArena {
	t.Helper()
	a, err := open(slabs*SlabSize, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

func at(a *testArena, r world.Ref) *uint64 {
	return (*uint64)(unsafe.Add(a.Base(), uintptr(r)*unitSize))
}

func words(a *testArena, class world.Class, r world.Ref) []uint64 {
	return unsafe.Slice(at(a, r), slotSizes[class]/8)
}

func mustPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	f()
}

func TestSlotSizesMatchTheWorld(t *testing.T) {
	want := map[world.Class]uintptr{
		world.Slot2: 1024 + 4*2, world.Slot4: 2048 + 16*2, world.Slot8: 4096 + 256*2 + 512,
		world.Slot16: 4096 * 2, world.SlotLight: 2048, world.SlotNoise: 64 * 2,
	}
	if len(slotSizes) != int(world.Classes) {
		t.Fatalf("%d sizes for %d classes", len(slotSizes), world.Classes)
	}
	for class, size := range slotSizes {
		if need := want[world.Class(class)]; size < need || size >= need+unitSize || size%unitSize != 0 {
			t.Errorf("class %d has %d bytes and needs %d", class, size, need)
		}
	}
}

func TestLimitIsChecked(t *testing.T) {
	for _, limit := range []int64{-1, 0, SlabSize - 1, MaxLimit + 1} {
		if _, err := open(limit, nil); err == nil {
			t.Errorf("a limit of %d bytes was accepted", limit)
		}
	}
}

func TestSlotsDoNotOverlap(t *testing.T) {
	a := newArena(t, 32)
	type slot struct {
		class world.Class
		ref   world.Ref
	}
	var slots []slot
	for class := range world.Classes {
		for range 2*SlabSize/int(slotSizes[class]) + 1 {
			ref := a.Alloc(class)
			if ref == 0 {
				t.Fatal("no slot left")
			}
			slots = append(slots, slot{class, ref})
		}
	}
	slices.SortFunc(slots, func(x, y slot) int { return int(x.ref) - int(y.ref) })
	for i := 1; i < len(slots); i++ {
		before := slots[i-1]
		if end := uintptr(before.ref)*unitSize + slotSizes[before.class]; end > uintptr(slots[i].ref)*unitSize {
			t.Fatalf("%+v reaches into %+v", before, slots[i])
		}
	}
}

func TestFreedSlotKeepsItsDataUntilReclaim(t *testing.T) {
	a := newArena(t, 8)
	for class := range world.Classes {
		old := a.Alloc(class)
		data := words(a, class, old)
		for i := range data {
			data[i] = uint64(i) + 7
		}
		a.Free(old)
		for range 100 {
			ref := a.Alloc(class)
			if ref == old {
				t.Fatalf("class %d: slot reused before Reclaim", class)
			}
			clear(words(a, class, ref))
		}
		for i, v := range data {
			if want := uint64(i) + 7; !poisonFreed && v != want || poisonFreed && v != ^uint64(0) {
				t.Fatalf("class %d: word %d of a freed slot is %#x", class, i, v)
			}
		}
		a.Reclaim()
		if ref := a.Alloc(class); ref != old {
			t.Fatalf("class %d: got slot %#x, the lowest free one is %#x", class, ref, old)
		}
	}
}

func TestFullArena(t *testing.T) {
	a := newArena(t, 2)
	perSlab := SlabSize / int(slotSizes[world.Slot16])
	var slots []world.Ref
	for range 2 * perSlab {
		slots = append(slots, a.Alloc(world.Slot16))
	}
	if slices.Contains(slots, 0) {
		t.Fatal("the arena is full too early")
	}
	if a.Alloc(world.Slot16) != 0 || a.Alloc(world.Slot4) != 0 {
		t.Fatal("slots beyond the limit")
	}
	if s := a.Stats(); s.Committed != s.Limit || s.Used != s.Limit || s.Limit != 2*SlabSize {
		t.Fatalf("%+v", s)
	}
	a.Free(slots[5])
	if a.Alloc(world.Slot16) != 0 {
		t.Fatal("a freed slot came back before Reclaim")
	}
	a.Reclaim()
	if got := a.Alloc(world.Slot16); got != slots[5] {
		t.Fatalf("got slot %#x", got)
	}
}

func TestIdleSlabsHelpAFullArena(t *testing.T) {
	a := newArena(t, int64(world.Classes))
	for class := range world.Classes {
		a.Free(a.Alloc(class))
	}
	a.Reclaim()
	perSlab := SlabSize / int(slotSizes[world.Slot16])
	got := 0
	for range world.Classes {
		for a.Alloc(world.Slot16) != 0 {
			got++
		}
		a.Reclaim()
	}
	if want := int(world.Classes) * perSlab; got != want {
		t.Fatalf("%d of %d slots", got, want)
	}
}

func TestEmptySlabsGoBackInSteps(t *testing.T) {
	const slabs = 12
	var reported []int64
	a, err := open(slabs*SlabSize, func(n int64) { reported = append(reported, n) })
	if err != nil {
		t.Fatal(err)
	}
	var slots []world.Ref
	for range slabs * (SlabSize / int(slotSizes[world.Slot16])) {
		slots = append(slots, a.Alloc(world.Slot16))
	}
	if n := a.Stats().Committed; n != slabs*SlabSize {
		t.Fatalf("%d bytes committed", n)
	}
	for _, s := range slots {
		a.Free(s)
	}
	for _, want := range []int64{8, 4, 1, 1} {
		a.Reclaim()
		if s := a.Stats(); s.Committed != want*SlabSize || s.Used != 0 {
			t.Fatalf("%+v, want %d slabs", s, want)
		}
	}
	for want := range int64(slabs) {
		if reported[want] != (want+1)*SlabSize {
			t.Fatalf("growth was reported as %v", reported)
		}
	}
	if last := reported[len(reported)-1]; last != SlabSize {
		t.Fatalf("the last report is %d", last)
	}
	if a.Alloc(world.SlotLight) == 0 {
		t.Fatal("returned slabs cannot be used again")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if a.Alloc(world.SlotLight) != 0 || a.Stats().Committed != 0 {
		t.Fatal("the arena works after Close")
	}
}

func TestWrongFreePanics(t *testing.T) {
	a := newArena(t, 4)
	slot := a.Alloc(world.Slot4)
	for _, ref := range []world.Ref{0, 1, slot + 1, slot + 33, slot + 33*992, slot + 33*993, 3 * SlabSize / unitSize, 1<<32 - 1} {
		mustPanic(t, func() { a.Free(ref) })
	}
	a.Free(slot)
	mustPanic(t, func() { a.Free(slot) })
	a.Reclaim()
	mustPanic(t, func() { a.Free(slot) })
	if s := a.Stats(); s.Used != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestRandomUseAgainstModel(t *testing.T) {
	const users = 8
	operations := 10_000_000
	if raceEnabled {
		operations = 1_000_000
	}
	a := newArena(t, 512)
	type slot struct {
		class world.Class
		ref   world.Ref
		stamp uint64
	}
	mark := func(s slot) {
		data := words(a, s.class, s.ref)
		data[0], data[s.stamp%uint64(len(data))], data[len(data)-1] = s.stamp, s.stamp, s.stamp
	}
	check := func(s slot) {
		data := words(a, s.class, s.ref)
		for _, v := range []uint64{data[0], data[s.stamp%uint64(len(data))], data[len(data)-1]} {
			if v != s.stamp {
				t.Errorf("slot %#x of class %d holds %#x, want %#x", s.ref, s.class, v, s.stamp)
				return
			}
		}
	}

	// Users hold the read side while they work, so the write side is the moment without readers.
	var turn sync.RWMutex
	var used [users][]slot
	var freed [users][]slot
	var serial atomic.Uint64
	var done, failed atomic.Bool
	reclaim := func() {
		turn.Lock()
		defer turn.Unlock()
		for u := range freed {
			for _, s := range freed[u] {
				if !poisonFreed {
					check(s)
				}
			}
			freed[u] = freed[u][:0]
		}
		a.Reclaim()
		var want int64
		for u := range used {
			for _, s := range used[u] {
				want += int64(slotSizes[s.class])
			}
		}
		if got := a.Stats(); got.Used != want || got.Committed < want || got.Committed > got.Limit {
			t.Errorf("%+v while the model uses %d bytes", got, want)
		}
		failed.Store(t.Failed())
	}

	var wg, engine sync.WaitGroup
	engine.Go(func() {
		for !done.Load() {
			reclaim()
		}
	})
	for u := range users {
		wg.Go(func() {
			random := rand.New(rand.NewPCG(uint64(u), 1))
			target := 0
			for n := 0; n < operations/users && !failed.Load(); {
				turn.RLock()
				for range 500 {
					if n%20_000 == 0 {
						target = random.IntN(8_000)
					}
					n++
					if len(used[u]) < target || len(used[u]) > 0 && random.IntN(2) == 0 && len(used[u]) == target {
						s := slot{class: world.Class(random.IntN(int(world.Classes))), stamp: serial.Add(1)}
						if s.ref = a.Alloc(s.class); s.ref == 0 {
							t.Error("the arena is full")
							break
						}
						mark(s)
						used[u] = append(used[u], s)
					} else if len(used[u]) > 0 {
						i := random.IntN(len(used[u]))
						s := used[u][i]
						used[u][i] = used[u][len(used[u])-1]
						used[u] = used[u][:len(used[u])-1]
						check(s)
						a.Free(s.ref)
						freed[u] = append(freed[u], s)
					}
				}
				turn.RUnlock()
			}
		})
	}
	wg.Wait()
	done.Store(true)
	engine.Wait()

	for u := range used {
		for _, s := range used[u] {
			check(s)
			a.Free(s.ref)
		}
		used[u] = nil
	}
	freed = [users][]slot{}
	for range 512 / trimPerReclaim {
		reclaim()
	}
	if s := a.Stats(); s.Used != 0 || s.Committed > int64(world.Classes)*SlabSize {
		t.Errorf("%+v after freeing everything", s)
	}
}

func TestAllocWhileReclaiming(t *testing.T) {
	a := newArena(t, 64)
	var wg sync.WaitGroup
	var done atomic.Bool
	for u := range uint64(4) {
		wg.Go(func() {
			for n := range uint64(50_000) {
				class := world.Class(n % uint64(world.Classes))
				ref := a.Alloc(class)
				if ref == 0 {
					continue
				}
				stamp := u<<32 | n
				data := words(a, class, ref)
				data[0], data[len(data)-1] = stamp, stamp
				if data[0] != stamp || data[len(data)-1] != stamp {
					t.Errorf("slot %#x is shared", ref)
				}
				a.Free(ref)
			}
		})
	}
	var engine sync.WaitGroup
	engine.Go(func() {
		for !done.Load() {
			a.Reclaim()
		}
	})
	wg.Wait()
	done.Store(true)
	engine.Wait()
	a.Reclaim()
	if s := a.Stats(); s.Used != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestSlotsDoNotAllocate(t *testing.T) {
	a := newArena(t, 8)
	a.Free(a.Alloc(world.Slot4))
	a.Reclaim()
	if n := testing.AllocsPerRun(1000, func() {
		x, y := a.Alloc(world.Slot4), a.Alloc(world.Slot4)
		a.Free(x)
		a.Free(y)
		a.Reclaim()
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkAllocFree(b *testing.B) {
	a := newArena(b, 256)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		a.Free(a.Alloc(world.Slot4))
		if i%1000 == 999 {
			a.Reclaim()
		}
	}
}

func BenchmarkAllocFreeParallel(b *testing.B) {
	a := newArena(b, 1024)
	var engine sync.Mutex
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for i := 0; pb.Next(); i++ {
			a.Free(a.Alloc(world.Slot4))
			if i%1000 == 999 && engine.TryLock() {
				a.Reclaim()
				engine.Unlock()
			}
		}
	})
}

// Two slabs fill up and empty again, so one of them is given back and taken from the system every time.
func BenchmarkSlabTurnover(b *testing.B) {
	a := newArena(b, 4)
	slots := make([]world.Ref, 2*SlabSize/slotSizes[world.Slot16])
	b.ReportAllocs()
	for b.Loop() {
		for i := range slots {
			slots[i] = a.Alloc(world.Slot16)
			*at(a, slots[i]) = 1
		}
		for _, s := range slots {
			a.Free(s)
		}
		a.Reclaim()
	}
}

// slowMemory is private memory that takes its time for a new slab.
type slowMemory struct {
	private
	use func(slab, slot unsafe.Pointer)
}

func (m *slowMemory) used(slab, slot unsafe.Pointer) { m.use(slab, slot) }

// What the system does for a new slab can take long, and nobody else may have to wait for it.
func TestNobodyWaitsForTheSystem(t *testing.T) {
	a := &testArena{}
	var slabs []uintptr
	m := &slowMemory{}
	m.use = func(slab, slot unsafe.Pointer) {
		slabs = append(slabs, uintptr(slab)-uintptr(a.Base()))
		if offset := uintptr(slot) - uintptr(slab); offset >= SlabSize || slices.Max(unsafe.Slice((*byte)(slot), 1)) != 0 {
			t.Errorf("the slot is %d bytes into the slab", offset)
		}
		if len(slabs) > 1 {
			return
		}
		// Both locks are free, or this would never come back.
		for _, class := range []world.Class{world.Slot4, world.SlotLight} {
			s := a.Alloc(class)
			clear(words(a, class, s))
			a.Free(s)
		}
		a.Reclaim()
	}
	if err := a.open(8*SlabSize, m, nil); err != nil {
		t.Fatal(err)
	}
	s := a.Alloc(world.Slot4)
	for range 10 {
		a.Alloc(world.Slot4)
	}
	if len(slabs) != 2 || slabs[0] == slabs[1] || uintptr(s)*unitSize/SlabSize != slabs[0]/SlabSize {
		t.Errorf("the system heard of the slabs at %d", slabs)
	}
	if err := a.Close(); err != nil {
		t.Error(err)
	}
}
