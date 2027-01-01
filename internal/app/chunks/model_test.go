package chunks

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// model knows what every chunk has to contain, however often it is loaded, saved and unloaded.
type model struct {
	*fixture
	r      *rand.Rand
	blocks map[geom.ChunkPos]map[geom.BlockPos]registry.State
	mobs   map[geom.ChunkPos]int
	edits  map[geom.ChunkPos]int
}

// checkDisk compares the saved chunk with the model.
func (m *model) checkDisk(p geom.ChunkPos) {
	im, herd := m.disk.saved("minecraft:overworld", p)
	for b, want := range m.blocks[p] {
		if im == nil {
			m.t.Fatalf("chunk %v is not saved", p)
		}
		if got := stateIn(im, b.X, b.Y, b.Z); got != want {
			m.t.Fatalf("saved chunk %v: block %v is %d, want %d", p, b, got, want)
		}
	}
	if len(herd) != m.mobs[p] {
		m.t.Fatalf("saved chunk %v: %d entities, want %d", p, len(herd), m.mobs[p])
	}
}

// promise returns a check that everything is on disk that has not changed since.
func (m *model) promise() func(error) {
	then := maps.Clone(m.edits)
	return func(err error) {
		if err != nil {
			return
		}
		for p, n := range then {
			if m.edits[p] == n {
				m.checkDisk(p)
			}
		}
	}
}

func (m *model) place() geom.ChunkPos { return at(m.r.Int32N(24)-12, m.r.Int32N(24)-12) }

func (m *model) check(l *tick.Level, p geom.ChunkPos) {
	c := l.Blocks.Column(p)
	for b, want := range m.blocks[p] {
		if got := c.Get(b.X, b.Y, b.Z); got != want {
			m.t.Fatalf("chunk %v: block %v is %d, want %d", p, b, got, want)
		}
	}
	if got := len(l.Ents.InChunk(p)); got != m.mobs[p] {
		m.t.Fatalf("chunk %v: %d entities, want %d", p, got, m.mobs[p])
	}
}

func (m *model) edit() {
	l := m.level(0)
	p := m.place()
	if l.Blocks.Column(p) == nil {
		return
	}
	m.edits[p]++
	if m.r.IntN(4) == 0 {
		m.mobs[p] = m.r.IntN(3)
		herd := l.Ents.(*mobStore)
		herd.chunks[p] = nil
		for range m.mobs[p] {
			herd.chunks[p] = append(herd.chunks[p], nbt.NewCompound().Put("id", "minecraft:cow"))
		}
		return
	}
	b := geom.BlockPos{X: p.X*16 + m.r.Int32N(16), Y: m.r.Int32N(100) - 64, Z: p.Z*16 + m.r.Int32N(16)}
	v := registry.State(m.r.IntN(len(m.data.States)))
	m.put(b, v)
	if m.blocks[p] == nil {
		m.blocks[p] = map[geom.BlockPos]registry.State{}
	}
	m.blocks[p][b] = v
}

// invariants compares what is kept up to date step by step with the same computed from nothing.
func (m *model) invariants(tickets []*Ticket) {
	lv := m.levels[0]
	loads, rings, ticks := map[geom.ChunkPos]int32{}, map[geom.ChunkPos]int32{}, map[geom.ChunkPos]int32{}
	for _, t := range tickets {
		if t.active >= 0 {
			around(t.at, t.active+1, func(p geom.ChunkPos, _ int) { rings[p]++ })
		}
		around(t.at, t.radius, func(p geom.ChunkPos, _ int) { loads[p]++ })
		around(t.at, t.active, func(p geom.ChunkPos, _ int) { ticks[p]++ })
	}
	regions, n := map[tick.RegionKey]int{}, 0
	for p, c := range lv.chunks {
		if c.pos != p || c.ticks != ticks[p] || c.ring != rings[p] || c.loads != loads[p]+int32(len(c.waiting)) {
			m.t.Fatalf("chunk %v: %d loads, %d rings and %d ticks, want %d, %d and %d", p, c.loads, c.ring, c.ticks, loads[p], rings[p], ticks[p])
		}
		if c.loads == 0 && c.state != loaded && c.state != leaving && c.state != loading {
			m.t.Fatalf("chunk %v in state %d is forgotten", p, c.state)
		}
		full := true
		around(p, 1, func(q geom.ChunkPos, _ int) { full = full && lv.world.Column(q) != nil })
		if want := full && ticks[p] > 0; c.active != want {
			m.t.Fatalf("chunk %v active: %v", p, c.active)
		}
		if want := full && rings[p] > 0; c.works != want {
			m.t.Fatalf("the blocks of chunk %v run: %v", p, c.works)
		}
		if c.active {
			regions[tick.RegionKey{X: p.X >> 2, Z: p.Z >> 2}]++
		}
		if c.state == loaded {
			n++
			if lv.loaded[c.index] != c || lv.world.Column(p) != c.column {
				m.t.Fatalf("chunk %v is listed wrong", p)
			}
		}
	}
	if n != len(lv.loaded) || n != lv.world.Len() || len(regions) != len(lv.busy) {
		m.t.Fatalf("%d chunks loaded, %d listed, %d in the world, %d regions listed of %d", n, len(lv.loaded), lv.world.Len(), len(lv.busy), len(regions))
	}
	for p := range loads {
		if lv.chunks[p] == nil {
			m.t.Fatalf("chunk %v has a ticket but is unknown", p)
		}
	}
}

// waiting checks that the tickets know all chunks that they wait for, and that the loader has these in the right order.
func (m *model) waiting(tickets []*Ticket) {
	lv := m.levels[0]
	for _, t := range tickets {
		known := map[*chunk]int{}
		for _, c := range t.waits {
			known[c]++
		}
		around(t.at, t.radius, func(p geom.ChunkPos, _ int) {
			c := lv.chunks[p]
			if n := known[c]; n > 1 || n == 0 && c.state != loaded {
				m.t.Fatalf("chunk %v in state %d is %d times in what a ticket waits for", p, c.state, n)
			}
			delete(known, c)
		})
		if len(known) > 0 {
			m.t.Fatalf("a ticket waits for %d chunks that it does not hold", len(known))
		}
	}
	l := m.loads
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, q := range []*queue{&l.queue, &l.making.queue, &l.renewal.queue} {
		for i, r := range *q {
			p := r.chunk.pos
			if r.index != i || r.home != q || i > 0 && q.Less(i, (i-1)/2) {
				m.t.Fatalf("the request for %v is at the wrong place", p)
			}
			if r.level == lv && (lv.chunks[p] != r.chunk || r.chunk.request != r) {
				m.t.Fatalf("the request for %v is forgotten", p)
			}
			if q == &l.queue && r.chunk.loads == 0 { // a job sends to the others even what nobody wants since it began
				m.t.Fatalf("nobody wants the chunk %v that is in the queue", p)
			}
			if t := r.by; r.rank != now && t != nil && within(p, t.at, t.radius) {
				if x, z := int(p.X-t.at.X), int(p.Z-t.at.Z); r.rank != x*x+z*z {
					m.t.Fatalf("chunk %v has rank %d for a ticket at %v", p, r.rank, t.at)
				}
			}
		}
	}
}

func TestNothingIsLostInAnyOrder(t *testing.T) {
	for seed := range uint64(4) {
		m := &model{r: seeded(7, seed), blocks: map[geom.ChunkPos]map[geom.BlockPos]registry.State{}, mobs: map[geom.ChunkPos]int{}, edits: map[geom.ChunkPos]int{}}
		m.fixture = open(t, func(f *fixture) {
			f.interval = 100
			if seed%2 == 1 {
				f.generator = &remote{Generator: f.generator, parallel: 4, before: func() { time.Sleep(time.Millisecond) }}
			}
		})
		for range 60 {
			m.disk.begun[m.place()] = true
		}
		l := m.level(0)
		m.heard.onLoad = m.check
		m.heard.onUnload = func(l *tick.Level, p geom.ChunkPos, save bool) bool {
			if m.r.IntN(10) == 0 {
				m.edit()
			}
			return save
		}
		var speed sync.Mutex
		pace := seeded(8, seed)
		m.disk.pace(func() time.Duration {
			speed.Lock()
			defer speed.Unlock()
			return time.Duration(pace.IntN(100)) * time.Microsecond
		})
		tickets := []*Ticket{m.Ticket(l, m.place(), 3, 2), m.Ticket(l, m.place(), 2, 0), m.Ticket(l, m.place(), 1, -1)}
		answers, asked := 0, 0
		saves, saved := 0, 0
		results := make(chan func(), 6000)
		for step := range 6000 {
			switch k := m.r.IntN(400); {
			case k < 40:
				t := tickets[m.r.IntN(3)]
				t.Move(at(t.at.X+m.r.Int32N(3)-1, t.at.Z+m.r.Int32N(3)-1))
			case k < 43:
				tickets[m.r.IntN(3)].Move(m.place())
			case k < 44:
				tickets[m.r.IntN(3)].Resize(m.r.IntN(5)-1, m.r.IntN(4)-1)
			case k < 50:
				m.Unload(l, m.place())
			case k < 54:
				p := m.place()
				c, err := m.Load(t.Context(), l, p, m.r.IntN(2) == 0)
				if err == nil && c.Pos != p || err != nil && !errors.Is(err, ErrAbsent) && !errors.Is(err, ErrStorage) {
					t.Fatalf("load %v: %v", p, err)
				}
			case k < 60:
				asked++
				m.Request(l, m.place(), m.r.IntN(2) == 0, func(error) { answers++ })
			case k < 61:
				m.disk.set(func() {
					if m.r.IntN(2) == 0 {
						m.disk.fail = errors.New("disk full")
					} else {
						m.disk.bad = map[[2]int32]bool{{m.r.Int32N(2) - 1, m.r.Int32N(2) - 1}: true}
					}
				})
			case k < 65:
				m.disk.set(func() { m.disk.fail, m.disk.bad = nil, nil })
			case k < 66:
				m.used.Store(95)
			case k < 76:
				m.used.Store(10)
			case k < 77:
				saves++
				check := m.promise()
				m.Save(func(err error) { results <- func() { check(err); saved++ } })
			case k < 78:
				saves++
				check := m.promise()
				m.SaveAll(m.r.IntN(2) == 0, func(err error) { check(err); saved++ })
			case k < 80:
				p := m.place()
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
					defer cancel()
					if c, err := m.Peek(ctx, l, p, true); err == nil {
						c.Release()
					}
				}()
			}
			for len(results) > 0 {
				(<-results)()
			}
			m.tick(m.edit, m.edit, m.engine.Serve)
			if step%50 == 0 {
				m.invariants(tickets)
				m.waiting(tickets)
			}
			if step%10 == 0 {
				time.Sleep(100 * time.Microsecond) // or the ticks run away from the background
			}
		}
		m.disk.set(func() { m.disk.fail, m.disk.bad, m.disk.delay = nil, nil, nil })
		m.used.Store(0)
		m.heard.onUnload = nil
		m.until("the requests are answered", func() bool { return answers == asked })
		m.until("all saving ends", func() bool { return saved+len(results) == saves })
		for _, ticket := range tickets {
			ticket.Release()
		}
		must(t, m.save())
		m.until("everything is unloaded", func() bool { return len(m.levels[0].chunks) == 0 })
		m.until("everything is written", func() bool { return m.writes.bytes.Load() == 0 })
		for p := range m.edits {
			m.checkDisk(p)
		}
		m.engine.Serve()
		must(t, m.Close()) // waits for copies that nobody took
		m.arena.Reclaim()
		if s := m.arena.Stats(); s.Used != 0 {
			t.Fatalf("%d bytes leaked", s.Used)
		}
		t.Logf("%d chunks edited, %d reads, %d writes, %d failures logged", len(m.blocks), len(m.disk.order()), m.disk.written(), m.log.count("cannot be saved"))
	}
}
