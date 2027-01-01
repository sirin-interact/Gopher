//go:build (linux || darwin) && !arenaheap

package offheap_test

import (
	"math/rand/v2"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/light"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
)

// These tests read while somebody writes. Without the versions they fail within a moment.

func mix(i int, v uint16) uint64 {
	h := (uint64(i)<<16 | uint64(v)) + 0x9E3779B97F4A7C15
	h = (h ^ h>>30) * 0xBF58476D1CE4E5B9
	return h ^ h>>27
}

func sumContent(blocks, biomes *[world.Volume]uint16) (h uint64) {
	for i, v := range blocks {
		h += mix(i, v) + mix(i+world.Volume, biomes[i])
	}
	return h
}

func sumLight(sky, glow *world.Levels) (h uint64) {
	for i := range sky {
		h += mix(i, uint16(sky[i])) + mix(i+world.Volume, uint16(glow[i]))
	}
	return h
}

// history knows the sum that something had at every version.
type history struct {
	first uint32
	sums  []uint64
}

func (h *history) record(t *testing.T, version uint32, sum uint64) {
	switch last := h.sums[len(h.sums)-1]; (version - h.first) / 2 {
	case uint32(len(h.sums)):
		h.sums = append(h.sums, sum)
	case uint32(len(h.sums) - 1):
		if sum != last {
			t.Fatal("a write has not changed the version")
		}
	default:
		t.Fatalf("version %d came after %d", version, h.first+uint32(len(h.sums)-1)*2)
	}
}

// has reports whether sum belongs to a version. A single write may be seen right before its version.
func (h *history) has(version uint32, sum uint64) bool {
	i := int((version - h.first) / 2)
	return version&1 == 0 && i < len(h.sums) && (h.sums[i] == sum || i+1 < len(h.sums) && h.sums[i+1] == sum)
}

func duration(race time.Duration) time.Duration {
	if testing.Short() {
		return race / 4
	}
	return race
}

// litter takes the slots that are free and leaves something in them.
func (r *realm) litter() {
	r.arena.Reclaim()
	for class := range world.Classes {
		var refs [4]world.Ref
		for i := range refs {
			if refs[i] = r.arena.Alloc(class); refs[i] != 0 {
				for j := range 16 {
					*(*uint64)(unsafe.Add(r.arena.Base(), int(refs[i])*64+j*8)) = ^uint64(0)
				}
			}
		}
		for _, ref := range refs {
			if ref != 0 {
				r.arena.Free(ref)
			}
		}
	}
	r.arena.Reclaim()
}

// watched are cells that some readers look at all the time. They share bytes where a section is packed.
var watched = []int{0, 1, 2, 3, world.Volume - 1}

type watchedCells struct {
	version        uint32
	blocks, biomes [5]uint16
}

func (k *watchedCells) sum() (h uint64) {
	for n := range watched {
		h += mix(n, k.blocks[n]) + mix(n+world.Volume, k.biomes[n])
	}
	return h
}

// TestCopiesAreMoments writes blocks, biomes and light in every form that a section can have, while others copy it. Each copy has
// to be what the section was after one of the writes.
func TestCopiesAreMoments(t *testing.T) {
	r := newListedRealm(t, 64<<20)
	w := r.world(t)
	p := geom.ChunkPos{X: -3, Z: 8}
	must(t, w.Add(w.Dim.NewColumn(p)))
	c := w.Column(p)
	const section = 2
	y := w.Dim.MinY>>4 + section - 1

	var s worldtest.Section
	if !r.seen.Read(&s, 1, p, y) {
		t.Fatal("the chunk is not listed")
	}
	blocks, biomes, sky, glow := s.Blocks, s.Biomes, s.Sky, s.Glow
	now := sumContent(&blocks, &biomes)
	content := history{s.Content, []uint64{now}}
	shine := history{s.Light, []uint64{sumLight(&sky, &glow)}}
	few := history{s.Content, []uint64{new(watchedCells).sum()}}
	glance := func() *watchedCells {
		k := new(watchedCells)
		for n, i := range watched {
			k.blocks[n], k.biomes[n] = blocks[i], biomes[i]
		}
		return k
	}
	// record comes after every single write, of which a version may only hide one.
	record := func() {
		version, light := r.seen.Versions(1, p, y)
		content.record(t, version, now)
		shine.record(t, light, sumLight(&sky, &glow))
		few.record(t, version, glance().sum())
	}

	type copied struct {
		content, light       uint32
		contentSum, lightSum uint64
	}
	var done atomic.Bool
	var wg sync.WaitGroup
	defer func() { done.Store(true); wg.Wait() }()
	readers := max(1, min(3, runtime.GOMAXPROCS(0)/2-1))
	copies, retries, glances := make([][]copied, readers), make([]int, readers), make([][]watchedCells, readers)
	for n := range readers {
		wg.Go(func() {
			var s worldtest.Section
			for !done.Load() {
				if !r.seen.Read(&s, 1, p, y) {
					t.Error("the chunk is not listed")
					return
				}
				retries[n] += s.Retries
				copies[n] = append(copies[n], copied{s.Content, s.Light, sumContent(&s.Blocks, &s.Biomes), sumLight(&s.Sky, &s.Glow)})
			}
		})
		wg.Go(func() {
			var k, last watchedCells
			for !done.Load() {
				for range 100 {
					if k.version = r.seen.Cells(k.blocks[:], k.biomes[:], 1, p, y, watched); k != last {
						glances[n] = append(glances[n], k)
						last = k
					}
				}
			}
		})
	}

	dice := rand.New(rand.NewPCG(3, 1))
	pick := func() int {
		if dice.IntN(3) == 0 {
			return watched[dice.IntN(len(watched))]
		}
		return dice.IntN(world.Volume)
	}
	shuffle := func(l *world.Levels) {
		switch dice.IntN(4) {
		case 0:
			*l = *world.Uniform(dice.IntN(2) == 0)
		default:
			for i := range l {
				l[i] = uint8(dice.Uint32())
			}
		}
	}
	var cells [world.Volume]uint16
	replace := func(span int) {
		first := dice.IntN(stateCount)
		for i := range cells {
			cells[i] = uint16((first + dice.IntN(span)) % stateCount)
		}
		if _, ok := c.Replace(section, &cells); !ok {
			t.Fatal("no memory")
		}
		blocks = cells
		now = sumContent(&blocks, &biomes)
		record()
	}
	blockAt := func(i int) geom.BlockPos {
		return geom.BlockPos{X: p.X<<4 + int32(i&15), Y: y<<4 + int32(i>>8), Z: p.Z<<4 + int32(i>>4&15)}
	}
	setBiome := func(i int, v uint16) {
		now += mix(i+world.Volume, v) - mix(i+world.Volume, biomes[i])
		biomes[i] = v
		at := blockAt(i)
		c.SetBiome(at.X, at.Y, at.Z, registry.ID(v))
		record()
	}
	for end, n := time.Now().Add(duration(2*time.Second)), 0; time.Now().Before(end); n++ {
		// Right at these numbers of states a section gets another form, which the next few writes do.
		span := []int{1, 2, 15, 16, 250, 256, stateCount}[dice.IntN(7)]
		switch kind := dice.IntN(12); kind {
		case 0, 1, 2:
			replace(span)
		case 3:
			c.Compact()
			record()
		case 4, 5:
			of, l := &sky, world.Sky
			if dice.IntN(2) == 0 {
				of, l = &glow, world.Glow
			}
			shuffle(of)
			must(t, c.SetLevels(l, section, of))
			record()
		case 6, 7: // both kinds at once
			a, err := c.BeginLight(world.Sky, section)
			must(t, err)
			b, err := c.BeginLight(world.Glow, section)
			must(t, err)
			shuffle(c.Levels(world.Sky, section))
			shuffle(c.Levels(world.Glow, section))
			for _, e := range []world.LightEdit{a, b} {
				if dice.IntN(4) == 0 {
					c.CancelLight(e)
				} else {
					c.EndLight(e)
				}
				if now := *c.Levels(e.Light, section); e.Light == world.Sky {
					sky = now
				} else {
					glow = now
				}
				record()
			}
		}
		for range dice.IntN(30) {
			i, v := pick(), uint16(dice.IntN(stateCount))
			if dice.IntN(4) == 0 {
				setBiome(i, v)
				continue
			}
			now += mix(i, v) - mix(i, blocks[i])
			blocks[i] = v
			w.Set(blockAt(i), registry.State(v))
			record()
		}
		// Many at once, without anything between them that could keep them in order.
		type write struct {
			at geom.BlockPos
			v  registry.State
		}
		var writes [64]write
		for k := range writes {
			i, v := pick(), cells[dice.IntN(len(cells))]
			if writes[k] = (write{blockAt(i), registry.State(v)}); v == blocks[i] {
				continue
			}
			now += mix(i, v) - mix(i, blocks[i])
			blocks[i] = v
			content.sums = append(content.sums, now)
			few.sums = append(few.sums, glance().sum())
		}
		for _, k := range writes {
			w.Set(k.at, k.v)
		}
		record() // finds out whether each had a version
		if n%3 == 0 {
			r.litter()
		}
		if n%100 == 0 { // back to the smallest form of biomes
			for i := range biomes {
				setBiome(i, 7)
			}
			c.Compact()
			record()
		}
	}
	done.Store(true)
	wg.Wait()

	total, tries, short := 0, 0, 0
	var wrongContent, wrongLight, wrongCells int
	for n := range readers {
		total, tries, short = total+len(copies[n]), tries+retries[n], short+len(glances[n])
		for _, k := range copies[n] {
			if !content.has(k.content, k.contentSum) {
				wrongContent++
			}
			if !shine.has(k.light, k.lightSum) {
				wrongLight++
			}
		}
		for _, k := range glances[n] {
			if !few.has(k.version, k.sum()) {
				wrongCells++
			}
		}
	}
	t.Logf("%d copies with %d more tries, %d looks at cells, %d versions of blocks, %d of light", total, tries, short, len(content.sums), len(shine.sums))
	if wrongContent+wrongLight+wrongCells > 0 {
		t.Fatalf("what never was in the world: %d sections, %d times light, %d times cells", wrongContent, wrongLight, wrongCells)
	}
	if total < 10 || tries == 0 || short < 100 && runtime.GOMAXPROCS(0) > 1 {
		t.Fatal("nobody read while something was written")
	}
}

// TestChunksComeAndGo loads and unloads chunks that want the same places, while others look for them. Nobody may ever find a part of
// another chunk, or of what has taken the memory since.
func TestChunksComeAndGo(t *testing.T) {
	r := newListedRealm(t, 64<<20)
	w := r.world(t)
	const many = 40
	at := func(i int) geom.ChunkPos { return geom.ChunkPos{X: int32(i%5) * 16, Z: int32(i/5) * 16} }
	fill := func(i, form int) *world.Column {
		c := w.Dim.NewColumn(at(i))
		var cells [world.Volume]uint16
		for n := range cells { // each form keeps the number of the chunk in the first cell, and the rest follows from it
			cells[n] = uint16(i + n%[...]int{1, 10, 200, 500}[form])
		}
		for y := 1; y <= sections; y++ {
			must(t, c.Fill(y, &cells))
			must(t, c.FillBiomes(y, cells[:]))
			must(t, c.SetLevels(world.Glow, y, world.Uniform(i%2 == 0)))
		}
		c.BuildHeights()
		return c
	}
	var done atomic.Bool
	var found, missing, wrong atomic.Int64
	var wg sync.WaitGroup
	defer func() { done.Store(true); wg.Wait() }()
	for n := range max(2, min(6, runtime.GOMAXPROCS(0)-2)) {
		wg.Go(func() {
			dice := rand.New(rand.NewPCG(uint64(n), 5))
			var s worldtest.Section
			for !done.Load() {
				i := dice.IntN(many)
				if !r.seen.Read(&s, 1, at(i), dice.Int32N(sections)-2) {
					missing.Add(1)
					continue
				}
				found.Add(1)
				repeat := 1
				for repeat < 500 && s.Blocks[repeat] != s.Blocks[0] {
					repeat++
				}
				for n, v := range s.Blocks {
					if int(v) != i+n%repeat || s.Biomes[n] != v {
						wrong.Add(1)
						break
					}
				}
				if s.Glow != *world.Uniform(i%2 == 0) {
					wrong.Add(1)
				}
			}
		})
	}
	dice := rand.New(rand.NewPCG(1, 9))
	changes := 0
	for end := time.Now().Add(duration(time.Second)); time.Now().Before(end); changes++ {
		if i := dice.IntN(many); !w.Remove(at(i)) {
			must(t, w.Add(fill(i, dice.IntN(4))))
		}
		if changes%2 == 0 {
			r.litter()
		}
	}
	done.Store(true)
	wg.Wait()
	t.Logf("%d changes, %d sections found and %d not", changes, found.Load(), missing.Load())
	if wrong.Load() > 0 {
		t.Fatalf("%d sections were not those of their chunk", wrong.Load())
	}
	if found.Load() < 10 || missing.Load() < 10 {
		t.Fatal("nobody read while chunks came and went")
	}
}

// Light is computed from nothing in many steps, and a lamp is dark after the first of them. Nobody may take that for the light.
func TestNobodySeesLightBeforeItIsDone(t *testing.T) {
	for _, c := range []struct {
		name            string
		columns, strips int
	}{{"an island", 2, 1}, {"an island in strips", 8, 2}} {
		t.Run(c.name, func(t *testing.T) { lightAndLook(t, c.columns, c.strips) })
	}
}

func lightAndLook(t *testing.T, columns, strips int) {
	r := newListedRealm(t, 64<<20)
	w := r.world(t)
	const at = 8<<8 | 8<<4 | 15 // next to the border, so that the next chunk gets light from here
	var island []*world.Column
	for x := range int32(columns) {
		c := w.Dim.NewColumn(geom.ChunkPos{X: x})
		if int(x) < columns-1 {
			var cells [world.Volume]uint16
			cells[at] = 2 // gives light of 14
			must(t, c.Fill(2, &cells))
		}
		c.BuildHeights()
		light.NewWorker(r.rules).Fill(c)
		must(t, w.Add(c))
		island = append(island, c)
	}
	var groups light.Islands
	workers := make([]*light.Worker, strips)
	for i := range workers {
		workers[i] = light.NewWorker(r.rules)
	}
	relight := func() {
		tasks := groups.Tasks(island, strips)
		if len(tasks) != strips {
			t.Fatalf("%d tasks, not %d", len(tasks), strips)
		}
		var wg sync.WaitGroup
		for i, task := range tasks {
			wg.Go(func() { workers[i].Run(w, task) })
		}
		wg.Wait()
	}
	relight()
	y := w.Dim.MinY>>4 + 1
	var done atomic.Bool
	var wg sync.WaitGroup
	right := make([]atomic.Int64, columns)
	defer func() {
		done.Store(true)
		wg.Wait()
	}()
	for x, c := range island {
		cell, want := at, uint8(14)
		if x > 0 { // what comes from the chunk before, in the middle from another strip
			cell, want = at&^15, 13
		}
		p := c.Pos
		if got := c.Levels(world.Glow, 2).At(cell); got != want {
			t.Fatalf("light of %d in %v at the start, not %d", got, p, want)
		}
		wg.Go(func() {
			var s worldtest.Section
			for !done.Load() {
				if !r.seen.Read(&s, 1, p, y) {
					t.Errorf("%v is not listed", p)
					return
				}
				if got := s.Glow.At(cell); got != want {
					t.Errorf("a light of %d in %v, not %d", got, p, want)
					return
				}
				right[x].Add(1)
				runtime.Gosched()
			}
		})
	}
	for start := time.Now(); time.Since(start) < time.Second; {
		for _, c := range island {
			c.Unlit()
		}
		relight()
		r.arena.Reclaim()
		runtime.Gosched()
	}
	done.Store(true)
	wg.Wait()
	for x := range right {
		if right[x].Load() == 0 {
			t.Errorf("nobody saw the light of chunk %d", x)
		}
	}
	t.Logf("right %d times in the first chunk", right[0].Load())
}
