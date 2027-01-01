package heap

import (
	"encoding/binary"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/roma/mem"
)

func testHeap(t testing.TB, size uint32) *Heap {
	s, err := mem.Reserve()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	h := New(s, Options{From: 1 << 30, To: 1<<30 + size})
	h.Referent = 8
	h.SetLayout(1, &Layout{Array: true, First: 12})                           // byte[]
	h.SetLayout(2, &Layout{Array: true, First: 12, Shift: 2, RefElems: true}) // Object[]
	h.SetLayout(3, &Layout{Size: 24, Refs: []uint32{8, 12}})                  // a pair with a number
	h.SetLayout(4, &Layout{Size: 16, Refs: []uint32{12}, Kind: Weak})         // WeakReference with a next
	h.SetLayout(5, &Layout{Size: 16, Refs: []uint32{12}, Kind: Soft})
	h.SetLayout(6, &Layout{Size: 16, Refs: []uint32{12}, Kind: Final})
	h.SetLayout(7, &Layout{Size: 16, Refs: []uint32{12}, Kind: Phantom})
	return h
}

func (h *Heap) bytesOf(r Ref) []byte         { return h.bytes(uint32(r)+12, *h.word(r, 8)) }
func (h *Heap) word(r Ref, o uint32) *uint32 { return (*uint32)(h.at(uint32(r) + o)) }

func (h *Heap) array(c *Cache, n uint32) Ref {
	r := h.Alloc(c, 1, 12+n)
	if r != 0 {
		*h.word(r, 8) = n
	}
	return r
}

func TestAlloc(t *testing.T) {
	h := testHeap(t, 256<<20)
	r := rand.New(rand.NewPCG(1, 2))
	var g sync.WaitGroup
	var mu sync.Mutex
	all := map[Ref]byte{}
	for w := range 8 {
		seed := r.Uint64()
		g.Go(func() {
			r := rand.New(rand.NewPCG(seed, 1))
			var c Cache
			mine := map[Ref]byte{}
			for i := range 20000 {
				n := uint32(r.IntN(200))
				if i%100 == 0 {
					n = uint32(r.IntN(200 << 10))
				}
				o := h.array(&c, n)
				if o == 0 {
					t.Error("full")
					return
				}
				b := h.bytesOf(o)
				for _, x := range b {
					if x != 0 {
						t.Errorf("%x is not empty", o)
						return
					}
				}
				p := byte(w*31+i)%255 + 1
				for j := range b {
					b[j] = p
				}
				mine[o] = p
			}
			h.Flush(&c)
			mu.Lock()
			for k, v := range mine {
				if all[k] != 0 {
					t.Errorf("%x was given out twice", k)
				}
				all[k] = v
			}
			mu.Unlock()
		})
	}
	g.Wait()
	seen := 0
	h.Each(func(o Ref) bool {
		p, ok := all[o]
		if !ok {
			t.Errorf("%x is unknown", o)
			return false
		}
		for _, x := range h.bytesOf(o) {
			if x != p {
				t.Errorf("%x has %d, not %d", o, x, p)
				return false
			}
		}
		if h.Find(uint64(o)) != o || h.Find(uint64(o)+8) != 0 && all[o+8] == 0 || h.Find(uint64(o)|1<<32) != 0 {
			t.Errorf("Find is wrong about %x", o)
		}
		seen++
		return true
	})
	if seen != len(all) {
		t.Errorf("%d of %d objects", seen, len(all))
	}
}

// collect does what the VM does, for programs that stand still.
func (h *Heap) collect(soft bool, caches []*Cache, roots ...Ref) []Ref {
	for _, c := range caches {
		h.Flush(c)
	}
	h.StartMark(soft)
	h.Roots(roots)
	h.Mark(4)
	p := h.FinishMark(4)
	for _, c := range caches {
		h.Flush(c)
	}
	h.StartSweep()
	h.Sweep()
	return p
}

func TestCollect(t *testing.T) {
	h := testHeap(t, 64<<20)
	var c Cache
	r := rand.New(rand.NewPCG(3, 4))
	keep := h.Alloc(&c, 2, 12+4*1000)
	*h.word(keep, 8) = 1000
	want := map[int]uint32{}
	for round := range 60 { // far more than fits without collecting
		for range 40000 {
			p := h.Alloc(&c, 3, 24)
			if p == 0 {
				t.Fatal("full in round", round)
			}
			v := r.Uint32()
			*h.word(p, 16) = v
			tail := h.array(&c, v%3000)
			if tail == 0 {
				t.Fatal("full in round", round)
			}
			for i, b := 0, h.bytesOf(tail); i < len(b); i++ {
				b[i] = byte(v)
			}
			*h.word(p, 8) = uint32(tail)
			if i := r.IntN(20000); i < 1000 {
				*h.word(keep, 12+4*uint32(i)) = uint32(p)
				want[i] = v
			}
			if h.fresh.Load() > 24<<20 {
				h.collect(false, []*Cache{&c}, keep, p)
			}
		}
		for i, v := range want {
			p := Ref(*h.word(keep, 12+4*uint32(i)))
			b := h.bytesOf(Ref(*h.word(p, 8)))
			if *h.word(p, 16) != v || len(b) != int(v%3000) || len(b) > 0 && (b[0] != byte(v) || b[len(b)-1] != byte(v)) {
				t.Fatalf("round %d: entry %d is damaged", round, i)
			}
		}
	}
	h.collect(false, []*Cache{&c}, keep)
	n := 0
	h.Each(func(Ref) bool { n++; return true })
	if n != 1+2*len(want) {
		t.Errorf("%d objects are left, %d are reachable", n, 1+2*len(want))
	}
	h.collect(false, []*Cache{&c})
	if s := h.Stats(); s.Used != 0 {
		t.Errorf("%+v", s)
	}
}

func TestReferences(t *testing.T) {
	h := testHeap(t, 16<<20)
	var c Cache
	c2 := []*Cache{&c}
	var refs []Ref
	for kind := uint32(4); kind <= 7; kind++ {
		for range 2 {
			r, o := h.Alloc(&c, kind, 16), h.Alloc(&c, 3, 24)
			*h.word(r, 8) = uint32(o)
			refs = append(refs, r)
		}
	}
	held := Ref(*h.word(refs[0], 8)) // of the first weak one
	inner := h.Alloc(&c, 3, 24)
	*h.word(Ref(*h.word(refs[4], 8)), 8) = uint32(inner) // behind a finalizer
	roots := append([]Ref{held}, refs...)
	p := h.collect(false, c2, roots...)
	got := map[Ref]bool{}
	for _, r := range p {
		got[r] = true
	}
	for i, want := range []struct{ pending, cleared bool }{{false, false}, {true, true}, {false, false}, {false, false}, {true, false}, {true, false}, {true, true}, {true, true}} {
		if got[refs[i]] != want.pending || (*h.word(refs[i], 8) == 0) != want.cleared {
			t.Errorf("reference %d: pending %v, referent %x", i, got[refs[i]], *h.word(refs[i], 8))
		}
	}
	if h.Find(uint64(inner)) == 0 {
		t.Error("what a finalizer can reach is gone")
	}
	h.collect(true, c2, roots...)
	if *h.word(refs[2], 8) != 0 {
		t.Error("a soft reference survives when memory is short")
	}
}

// TestBeside changes a graph while it is marked. Each thread moves the only reference to an object from one place to another all the time.
func TestBeside(t *testing.T) {
	h := testHeap(t, 128<<20)
	const threads = 4
	var stop atomic.Bool
	var world sync.RWMutex
	caches := make([]*Cache, threads)
	tables := make([]Ref, threads)
	for i := range caches {
		caches[i] = new(Cache)
		tables[i] = h.Alloc(caches[i], 2, 12+4*4096)
		*h.word(tables[i], 8) = 4096
	}
	store := func(r Ref, o uint32, v Ref) {
		p := h.word(r, o)
		if h.Marking() {
			h.Pre(Ref(atomic.LoadUint32(p)))
		}
		atomic.StoreUint32(p, uint32(v))
	}
	var g sync.WaitGroup
	for w := range threads {
		g.Go(func() {
			r := rand.New(rand.NewPCG(uint64(w), 9))
			c, table := caches[w], tables[w]
			for n := uint32(0); !stop.Load(); n++ {
				world.RLock()
				for range 64 {
					i, j := uint32(r.IntN(4096)), uint32(r.IntN(4096))
					if r.IntN(3) == 0 {
						b := h.array(c, 100)
						if b == 0 {
							t.Error("full")
							stop.Store(true)
							break
						}
						binary.LittleEndian.PutUint32(h.bytesOf(b), 0xabcdef)
						store(table, 12+4*i, b)
						continue
					}
					a := Ref(atomic.LoadUint32(h.word(table, 12+4*i)))
					b := Ref(atomic.LoadUint32(h.word(table, 12+4*j)))
					store(table, 12+4*i, b)
					store(table, 12+4*j, a)
					for _, x := range []Ref{a, b} {
						if x != 0 && (*h.word(x, 0) != 1 || binary.LittleEndian.Uint32(h.bytesOf(x)) != 0xabcdef) {
							t.Errorf("object %x is gone", x)
							stop.Store(true)
							world.RUnlock()
							return
						}
					}
				}
				world.RUnlock()
			}
		})
	}
	for range 150 {
		world.Lock()
		for _, c := range caches {
			h.Flush(c)
		}
		h.StartMark(false)
		world.Unlock()
		h.Roots(tables)
		h.Mark(2)
		world.Lock()
		h.FinishMark(2)
		for _, c := range caches {
			h.Flush(c)
		}
		h.StartSweep()
		world.Unlock()
		h.Sweep()
	}
	stop.Store(true)
	g.Wait()
}

func TestFull(t *testing.T) {
	h := testHeap(t, 4<<20)
	var c Cache
	for h.array(&c, 100<<10) != 0 {
	}
	n := 0
	for h.array(&c, 20) != 0 {
		n++
	}
	if n == 0 && h.freed > 0 {
		t.Error("small objects do not use what is left")
	}
	if h.array(&c, 5<<20) != 0 || h.array(&c, 20) != 0 {
		t.Error("there is no end")
	}
	h.collect(false, []*Cache{&c})
	if h.array(&c, 3<<20) == 0 {
		t.Error("nothing is free after a collection")
	}
}

func BenchmarkAlloc32(b *testing.B) {
	h := testHeap(b, 1<<30)
	var c Cache
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		if h.Alloc(&c, 3, 32) == 0 {
			h.collect(false, []*Cache{&c})
		}
	}
}
