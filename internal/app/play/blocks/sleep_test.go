package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

// jealous is a plugin that hears of every item and refuses some.
type jealous struct {
	Quiet
	said   []string
	refuse registry.ID
	swap   registry.ID // for the gift
	gift   item.Stack
}

func (*jealous) Wants() Frequent { return Transfers }

func (j *jealous) Transferring(from, to Place, s *item.Stack, pull bool) bool {
	j.said = append(j.said, fmt.Sprint(from.Pos, to.Pos, s.Item, s.Count, pull))
	if s.Item == j.swap {
		*s = j.gift
	}
	return s.Item != j.refuse
}

func (j *jealous) Collecting(at Place, e *entity.Entity) bool {
	j.said = append(j.said, fmt.Sprint(at.Pos, e.ID))
	return true
}

// yard is a scene for hoppers to which anything can happen.
type yard struct {
	*scene
	ears    *jealous
	set     Settings
	resting map[geom.ChunkPos]bool
}

func newYard(t *testing.T, set Settings) *yard {
	y := &yard{ears: &jealous{refuse: registry.None, swap: registry.None}, set: set, resting: map[geom.ChunkPos]bool{}}
	y.scene = newScene(t, func(e *Env) {
		e.Listener = y.ears
		e.Settings = func(*tick.Level) Settings { return y.set }
		e.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return !y.resting[p] }
	}).floor()
	y.crowd.cargo = map[*entity.Entity]Inventory{}
	return y
}

// yardSize is small, so that much of what happens has something to do with each other. The yard lies on the corner of four chunks.
const yardSize = 5

var furniture = []string{
	"air", "air", "stone", "glass", "chest[facing=north,type=single]", "chest[facing=north,type=left]", "chest[facing=north,type=right]", "barrel", "dropper", "furnace", "composter",
	"trapped_chest[facing=north,type=single]", "redstone_block", "chiseled_bookshelf",
	"hopper[facing=down]", "hopper[facing=down]", "hopper[facing=east]", "hopper[facing=west]", "hopper[facing=north]", "hopper[facing=south]", "hopper[facing=down]",
}

// happen does one of the things that players, plugins and the world do to a yard. The same source gives the same.
func (y *yard) happen(r *rand.Rand) string {
	at := p3(r.Int32N(yardSize)-2, 1+r.Int32N(yardSize), r.Int32N(yardSize)-2)
	middle := geom.Vec3{X: float64(at.X) + r.Float64(), Y: float64(at.Y) + r.Float64(), Z: float64(at.Z) + r.Float64()}
	things := []string{"stone", "dirt", "book"}
	switch n := r.IntN(22); n {
	case 0, 1, 2:
		what := furniture[r.IntN(len(furniture))]
		y.put(at, what)
		return fmt.Sprint("put ", what, at)
	case 3:
		s := y.state(furniture[r.IntN(len(furniture))])
		y.l.set(at, s, 0) // as plugins do without physics
		return fmt.Sprint("set ", at)
	case 4:
		y.b.BreakAt(y.l.Level, at, true, nil)
		return fmt.Sprint("break ", at)
	case 5, 6, 7, 8:
		name, count := things[r.IntN(len(things))], r.Int32N(70)
		slot := r.IntN(27)
		if d := y.l.storageAt(at); d != nil && d.Machine == nil {
			y.stock(at, slot%d.Inventory.Len(), name, min(count, 64))
		}
		return fmt.Sprint("stock ", at)
	case 9:
		if d := y.l.storageAt(at); d != nil && d.Machine == nil {
			for i := range d.Inventory.Len() {
				y.stock(at, i, "stone", 64)
			}
		}
		return fmt.Sprint("fill ", at)
	case 10:
		if d := y.l.storageAt(at); d != nil && d.Machine == nil {
			for i := range d.Inventory.Len() {
				d.Inventory.Set(i, item.Stack{})
			}
		}
		return fmt.Sprint("empty ", at)
	case 11, 12:
		y.crowd.Spawn(nil, y.data.ID("minecraft:entity_type", "minecraft:item"), middle, geom.Vec3{}, &lying{y.item(things[r.IntN(len(things))], 1+r.Int32N(3))})
		return fmt.Sprint("drop ", middle)
	case 13:
		e := y.crowd.add("cow", middle) // which stands in for a cart with a chest
		v := goods{}.Inventory(5)
		v.Set(0, y.item("stone", r.Int32N(3)))
		y.crowd.cargo[e] = v
		return fmt.Sprint("cart ", middle)
	case 14, 15:
		all := slices.SortedFunc(y.crowd.store.All(), func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
		if len(all) == 0 {
			return "nobody"
		}
		e := all[r.IntN(len(all))]
		if n == 14 {
			y.crowd.Remove(nil, e)
			return fmt.Sprint("gone ", e.ID)
		}
		e.Body.Pos = middle
		y.crowd.store.Moved(e)
		return fmt.Sprint("move ", e.ID, middle)
	case 16:
		list := nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("Slot", int8(0)).Put("id", int32(y.item("dirt", 1).Item)).Put("count", int32(2)))
		data := nbt.NewCompound().Put("Items", list).Put("TransferCooldown", r.Int32N(9))
		if r.IntN(3) == 0 {
			data = nbt.NewCompound().Put("LootTable", "test:loot")
		}
		if d := y.l.storageAt(at); d != nil && d.Machine == nil {
			y.b.SetEntityData(y.l.Level, at, data)
		}
		return fmt.Sprint("data ", at)
	case 17:
		c, section := y.l.world.Column(at.Chunk()), int((at.Y-y.l.Dim.MinY)>>4)+1
		var cells Cells
		c.Blocks(section).Unpack(cells[:])
		for range 3 {
			p := p3(at.X, 1+r.Int32N(yardSize), at.Z)
			cells[int(p.Y&15)<<8|int(p.Z&15)<<4|int(p.X&15)] = uint16(y.state(furniture[r.IntN(len(furniture))]))
		}
		y.b.Edit(y.l.Level, c, section, &cells)
		return fmt.Sprint("edit ", at)
	case 18:
		p := at.Chunk()
		y.resting[p] = !y.resting[p]
		return fmt.Sprint("rest ", p, y.resting[p])
	case 19:
		y.ears.refuse, y.ears.swap, y.ears.gift = registry.None, registry.None, y.item("book", 1)
		switch r.IntN(4) {
		case 0, 1:
			y.ears.refuse = y.item("stone", 1).Item
		case 2:
			y.ears.swap = y.item("dirt", 1).Item
		}
		return fmt.Sprint("refuse ", y.ears.refuse, " swap ", y.ears.swap)
	case 20:
		if r.IntN(3) == 0 {
			y.set.HopperCheck, y.set.HopperWaits, y.set.HopperShortens = 1+3*r.Int32N(2), r.IntN(2) == 0, r.IntN(2) == 0
			y.b.Reconfigure()
		}
		return fmt.Sprint("settings ", y.set.HopperCheck, y.set.HopperWaits, y.set.HopperShortens)
	case 21:
		y.put(at, "chest[facing=north,type=left]")
		y.put(p3(at.X-1, at.Y, at.Z), "chest[facing=north,type=right]")
		y.put(p3(at.X-r.Int32N(2), at.Y-1, at.Z), "hopper[facing=down]")
		return fmt.Sprint("large chest ", at)
	}
	return ""
}

// tell describes everything in the yard that a hopper has to do with.
func (y *yard) tell() string {
	var b strings.Builder
	for x := int32(-3); x <= 3; x++ {
		for h := int32(1); h <= yardSize+1; h++ {
			for z := int32(-3); z <= 3; z++ {
				p := p3(x, h, z)
				d := y.l.peek(p)
				if d == nil {
					continue
				}
				fmt.Fprint(&b, p, y.text(p), " ", d.cooldown, d.table)
				for i := range d.Inventory.Len() {
					if s := d.Inventory.Get(i); s.Count > 0 {
						fmt.Fprint(&b, " ", i, ":", s.Item, "x", s.Count)
					}
				}
				b.WriteString("\n")
			}
		}
	}
	for _, e := range slices.SortedFunc(y.crowd.store.All(), func(a, b *entity.Entity) int { return int(a.ID - b.ID) }) {
		fmt.Fprint(&b, e.ID, y.crowd.Stack(e))
		if v := y.crowd.cargo[e]; v != nil {
			fmt.Fprint(&b, v.Get(0), v.Get(1))
		}
	}
	fmt.Fprint(&b, y.crowd.dropped, y.ears.said)
	return b.String()
}

// TestNobodyCanTellWhoSleeps lets the same things happen in two yards, in one of which nobody ever sleeps.
func TestNobodyCanTellWhoSleeps(t *testing.T) {
	rounds := 25
	if testing.Short() || race.Enabled {
		rounds = 5
	}
	slept, turns := 0, 0
	for round := range rounds {
		set := Usual()
		set.HopperWaits, set.HopperShortens = round%3 != 1, round%4 == 1
		if round%5 == 4 {
			set.HopperCheck = 4
		}
		if round%7 == 6 {
			set.HopperPause, set.HopperAmount = 3, 5
		}
		var story []string
		x, y := rand.New(rand.NewPCG(uint64(round), 2)), rand.New(rand.NewPCG(uint64(round), 2))
		a, b := newYard(t, set), newYard(t, set)
		for step := range 500 {
			for range x.IntN(3) {
				story = append(story, a.happen(x))
			}
			for range y.IntN(3) {
				b.happen(y)
			}
			ticks := 1 + x.IntN(6)
			y.IntN(6)
			for range ticks {
				a.run(1)
				b.l.wakeAll()
				b.run(1)
				for _, k := range a.l.tickers {
					if turns++; k.asleep {
						slept++
					}
				}
				if got, want := a.tell(), b.tell(); got != want {
					t.Fatalf("round %d, step %d: after %q\n%s", round, step, story[max(0, len(story)-12):], differences(got, want))
				}
			}
			if step%50 == 0 {
				a.checkBeds()
			}
		}
	}
	if share := float64(slept) / float64(turns); share < 0.3 {
		t.Errorf("only %.0f%% of the turns were slept through, so this proves little", 100*share)
	} else {
		t.Logf("%.0f%% of %d turns were slept through", 100*share, turns)
	}
}

func differences(got, want string) string {
	var b strings.Builder
	x, y := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(x), len(y)) {
		var with, without string
		if i < len(x) {
			with = x[i]
		}
		if i < len(y) {
			without = y[i]
		}
		if with != without {
			at := 0
			for at < min(len(with), len(without)) && with[at] == without[at] {
				at++
			}
			from := max(0, at-120)
			fmt.Fprintf(&b, "with sleepers %s\nwithout       %s\n", with[from:min(len(with), at+80)], without[from:min(len(without), at+80)])
		}
	}
	return b.String()
}

// checkBeds looks for sleepers that nobody can wake, and for beds of those that are gone.
func (y *yard) checkBeds() {
	y.t.Helper()
	beds, total := 0, uint32(0)
	for _, k := range y.l.tickers {
		for _, p := range k.beds {
			if beds++; !slices.Contains(y.l.sleepers.at[p], k) {
				y.t.Errorf("nobody at %v knows of the hopper at %v", p, k.at)
			}
		}
	}
	known := 0
	for _, list := range y.l.sleepers.at {
		known += len(list)
	}
	for _, n := range y.l.sleepers.wards {
		total += n
	}
	if known != beds || int(total) != beds {
		y.t.Errorf("%d beds, but %d are known and %d counted", beds, known, total)
	}
}

// TestSleepersWakeAtOnce does not leave it to the turn that comes in any case.
func TestSleepersWakeAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		before func(s *scene)
		change func(s *scene)
	}{
		"something in the chest above": {func(s *scene) { s.put(p3(0, 2, 0), "chest") }, func(s *scene) { s.stock(p3(0, 2, 0), 3, "stone", 1) }},
		"a chest with something above": {func(*scene) {}, func(s *scene) {
			s.put(p3(0, 2, 0), "chest")
			s.stock(p3(0, 2, 0), 0, "stone", 1)
		}},
		"something in the other half of the chest above": {func(s *scene) {
			s.put(p3(0, 2, 0), "chest[facing=north,type=left]")
			s.put(p3(1, 2, 0), "chest[facing=north,type=right]")
			s.put(p3(-1, 2, 0), "chest[facing=north,type=right]")
		}, func(s *scene) {
			first, second, double := s.l.halves(p3(0, 2, 0), s.l.get(p3(0, 2, 0)))
			if !double {
				s.t.Error("this is no large chest")
			}
			if first == p3(0, 2, 0) {
				first = second
			}
			s.stock(first, 0, "stone", 1)
		}},
		"the owner wants vehicles to be found": {func(s *scene) {
			s.l.settings.HopperShortens = true
			s.put(p3(0, 2, 0), "stone")
			e := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 2, Z: 0.5}) // which stands in for a cart with a chest
			v := goods{}.Inventory(5)
			v.Set(0, s.item("stone", 1))
			s.crowd.cargo = map[*entity.Entity]Inventory{e: v}
		}, func(s *scene) { s.l.obey(Usual()) }},
		"an item falls into it": {func(*scene) {}, func(s *scene) {
			s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), geom.Vec3{X: 0.5, Y: 2, Z: 0.5}, geom.Vec3{}, &lying{s.item("stone", 1)})
		}},
		"somebody puts something in": {func(*scene) {}, func(s *scene) { s.stock(p3(0, 1, 0), 0, "stone", 1) }},
		"the power goes": {func(s *scene) {
			s.put(p3(0, 1, 1), "redstone_block")
			s.stock(p3(0, 1, 0), 0, "stone", 1)
		}, func(s *scene) { s.put(p3(0, 1, 1), "air") }},
		"a chest in front": {func(s *scene) {
			s.stock(p3(0, 1, 0), 0, "stone", 1)
			s.put(p3(1, 1, 0), "air")
		}, func(s *scene) { s.put(p3(1, 1, 0), "chest") }},
	} {
		s := newScene(t).floor()
		s.put(p3(1, 1, 0), "chest")
		s.put(p3(0, 1, 0), "hopper[facing=east]")
		c.before(s)
		s.run(20)
		if k := s.l.tickers[0]; !k.asleep {
			t.Errorf("%s: the hopper does not sleep", name)
		}
		c.change(s)
		if wait := s.until(60, name, func() bool { return s.count(p3(1, 1, 0)) == 1 }); wait > 10 {
			t.Errorf("%s: it takes %d ticks", name, wait)
		}
	}
}

func TestVisitorsDuringBlockEntityTurns(t *testing.T) {
	s := newScene(t).floor()
	first := p3(-32, 1, -32)
	s.put(first, "furnace")
	for i := range int32(160) {
		s.put(p3(i%16*2-16, 1, i/16*2-10), "hopper")
	}
	s.run(2)
	if s.l.turns.looking != 160 || !s.l.visitors(s.crowd.store) {
		t.Fatal("expected sparse hopper checks")
	}
	drop := func(p pos) *entity.Entity {
		at := geom.Vec3{X: float64(p.X) + 0.5, Y: 2, Z: float64(p.Z) + 0.5}
		return s.crowd.Spawn(nil, s.data.ID("minecraft:entity_type", "minecraft:item"), at, geom.Vec3{}, &lying{s.item("stone", 1)})
	}
	a, b, c := p3(-8, 1, -10), p3(2, 1, -8), p3(8, 1, 8)
	drop(a)
	s.run(1)
	if s.count(a) != 1 {
		t.Fatal("missed a drop over a sleeping hopper")
	}
	// Moving across a block in the same chunk is enough to matter.
	e := drop(p3(3, 1, -8))
	s.l.kind(s.l.get(first)).run = func(*level, pos, state, blockEntity) {
		e.Body.Pos.X--
		if !s.crowd.store.Shifted(e) {
			t.Fatal("item changed chunk")
		}
		drop(c)
	}
	s.l.wakeAt(first)
	s.run(1)
	if s.count(b) != 1 || s.count(c) != 1 {
		t.Fatal("did not see a visitor from an earlier turn")
	}
}

// hall is a big floor of hoppers with beings of all sizes between and above them.
type hall struct {
	*scene
	r      *rand.Rand
	low    int32
	beings []*entity.Entity
}

func newHall(t *testing.T, seed uint64) *hall {
	h := &hall{scene: newScene(t).floor(), r: rand.New(rand.NewPCG(seed, 5)), low: int32(seed%2) * 15} // every other one begins with a section
	h.crowd.cargo = map[*entity.Entity]Inventory{}
	h.l.kind(h.state("furnace")).run = func(*level, pos, state, blockEntity) {
		if h.r.IntN(3) == 0 {
			h.happen()
		}
	}
	for i := range int32(200) {
		if i%67 == 5 {
			h.put(p3(i%15*2-15, h.low+7, i/15*2-14), "furnace")
		}
		p := p3(i%15*2-15, h.low+1+h.r.Int32N(3)*2, i/15*2-14)
		h.put(p, "hopper[facing="+[]string{"down", "east", "north", "west", "south"}[h.r.IntN(5)]+"]")
		if h.r.IntN(3) == 0 {
			h.stock(p, h.r.IntN(5), "dirt", 1+h.r.Int32N(9))
		}
	}
	return h
}

func (h *hall) somewhere() geom.Vec3 {
	return geom.Vec3{X: h.r.Float64()*40 - 21, Y: float64(h.low) + h.r.Float64()*9, Z: h.r.Float64()*40 - 21}
}

// happen lets somebody come, go, grow or move, in each of the ways in which the store hears of it.
func (h *hall) happen() {
	x := h.crowd.store
	h.beings = slices.DeleteFunc(h.beings, func(e *entity.Entity) bool { return e.Removed != entity.Alive })
	n := h.r.IntN(12)
	if len(h.beings) == 0 {
		n = 0
	}
	switch {
	case n < 4:
		kind := h.data.ID("minecraft:entity_type", "minecraft:item")
		h.beings = append(h.beings, h.crowd.Spawn(nil, kind, h.somewhere(), geom.Vec3{}, &lying{h.item("stone", 1+h.r.Int32N(3))}))
		return
	case n == 4:
		e := h.crowd.add("cow", h.somewhere()) // which stands in for a cart with a chest
		v := goods{}.Inventory(3)
		v.Set(0, h.item("book", h.r.Int32N(9)))
		h.beings, h.crowd.cargo[e] = append(h.beings, e), v
		return
	}
	e := h.beings[h.r.IntN(len(h.beings))]
	switch n {
	case 5:
		if len(h.beings) > 60 {
			x.Remove(e.ID, entity.Discarded)
		}
	case 6:
		e.Body.Size.Width = []float32{0.25, 3, 11, 30, 40}[h.r.IntN(5)]
		x.Moved(e)
	case 7:
		e.Body.Size.Width = 0.5
		x.Moved(e)
	case 8:
		e.Body.Pos = h.somewhere()
		x.Moved(e)
	default: // a step
		to := geom.Vec3{X: e.Body.Pos.X + h.r.Float64()*2 - 1, Y: float64(h.low) + h.r.Float64()*6, Z: e.Body.Pos.Z + h.r.Float64()*2 - 1}
		same := entity.ChunkAt(to) == entity.ChunkAt(e.Body.Pos)
		if e.Body.Pos = to; same && n == 9 {
			x.Stir()
		} else if !same || !x.Shifted(e) {
			x.Moved(e)
		}
	}
}

func (h *hall) tell() string {
	var b strings.Builder
	for _, k := range h.l.tickers {
		if d := h.l.peek(k.at); d != nil && d.Machine == nil {
			fmt.Fprint(&b, k.at, d.cooldown)
			for i := range d.Inventory.Len() {
				fmt.Fprint(&b, " ", d.Inventory.Get(i).Item, "x", d.Inventory.Get(i).Count)
			}
			b.WriteString("\n")
		}
	}
	for _, e := range h.beings {
		fmt.Fprint(&b, e.ID, e.Removed, h.crowd.Stack(e))
		if v := h.crowd.cargo[e]; v != nil {
			fmt.Fprint(&b, v.Get(0), v.Get(1), v.Get(2))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// TestVisitorsAreFoundFromBothSides lets the same things happen in two halls. In one of them each hopper searches on its own.
func TestVisitorsAreFoundFromBothSides(t *testing.T) {
	rounds := uint64(4)
	if testing.Short() || race.Enabled {
		rounds = 2
	}
	looked, turns := 0, 0
	for round := range rounds {
		a, b := newHall(t, round), newHall(t, round)
		for i := range 400 {
			for _, h := range []*hall{a, b} {
				for range h.r.IntN(3) {
					h.happen()
				}
			}
			b.l.turns.crowded = 2
			a.run(1)
			b.run(1)
			if turns++; a.l.turns.crowded == 0 {
				looked++
			}
			if got, want := a.tell(), b.tell(); got != want {
				t.Fatalf("round %d, tick %d:\n%s", round, i, differences(got, want))
			}
		}
	}
	t.Logf("looked for beds in %d of %d ticks", looked, turns)
	if looked < turns/4 {
		t.Error("this proves little")
	}
}

// TestHopperThatHadNoTurn wakes a hopper whose chunk was at rest when its turn came. It waits like one that has not had a turn.
func TestHopperThatHadNoTurn(t *testing.T) {
	resting := false
	s := newScene(t, func(e *Env) {
		e.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return !resting || p.X != 1 }
	}).floor()
	sleeper, clock, giver := p3(16, 1, 0), p3(0, 1, 4), p3(15, 1, 0)
	s.put(sleeper, "hopper")
	s.put(clock, "furnace")
	s.put(giver, "hopper[facing=east]")
	s.run(2)
	resting = true
	for (s.l.world.Time+1)%sureEvery != 0 {
		s.run(1)
	}
	s.l.kind(s.l.get(clock)).run = func(*level, pos, state, blockEntity) {
		resting = false // as when a plugin brings a player here
		s.stock(giver, 0, "stone", 1)
	}
	s.l.wakeAt(clock)
	s.run(1)
	if d := s.l.peek(sleeper); s.count(sleeper) != 1 || d.cooldown != s.l.settings.HopperPause {
		t.Fatalf("holds %d, waits for %d ticks", s.count(sleeper), d.cooldown)
	}
}

// TestWaitingHoppersAskOnce counts how often full hoppers want to know whether their chunk works, and stops it in the middle of a tick.
func TestWaitingHoppersAskOnce(t *testing.T) {
	asked, resting := 0, false
	s := newScene(t, func(e *Env) {
		e.Active = func(*tick.Level, geom.ChunkPos) bool { asked++; return !resting }
	}).floor()
	var all []pos
	for i := range int32(40) {
		p := p3(i%8*2, 2, i/8*2)
		if i == 20 {
			s.put(p, "furnace")
			continue
		}
		s.put(p3(p.X, 1, p.Z), "dropper")
		s.put(p, "hopper[facing=down]")
		for slot := range 9 {
			s.stock(p3(p.X, 1, p.Z), slot, "dirt", 64)
			s.stock(p, slot%5, "stone", 64)
		}
		all = append(all, p)
	}
	stop := false
	s.l.kind(s.state("furnace")).run = func(*level, pos, state, blockEntity) { resting = resting || stop }
	s.run(80)
	s.until(sureEvery, "all of them wait for some ticks more", func() bool {
		asked = 0
		for _, k := range s.l.tickers {
			if d := s.l.peek(k.at); d.Machine == nil && (!k.asleep || d.cooldown < 3 || (s.l.world.Time+2+int64(k.slot))%sureEvery < 2) {
				return false
			}
		}
		return true
	})
	cooldowns := func() (list []int32) {
		for _, p := range all {
			list = append(list, s.l.peek(p).cooldown)
		}
		return list
	}
	before := cooldowns()
	s.run(1)
	if asked > 10 {
		t.Errorf("39 hoppers in one chunk ask %d times", asked)
	}
	stop = true
	s.run(1)
	for i, left := range cooldowns() {
		want := before[i] - 2
		if i >= 20 {
			want++
		}
		if left != want {
			t.Errorf("hopper %d waits for %d ticks, want %d", i, left, want)
		}
	}
}

// TestSleepersSeeChunksThatComeBack has a hopper at the border of a chunk that is not loaded.
func TestSleepersSeeChunksThatComeBack(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(16, 1, 0), "chest")
	s.put(p3(15, 1, 0), "hopper[facing=east]")
	kind := s.l.entity(p3(16, 1, 0)).Type
	s.l.world.Remove(geom.ChunkPos{X: 1})
	s.stock(p3(15, 1, 0), 0, "stone", 1)
	s.run(20)
	if !s.l.tickers[0].asleep || s.count(p3(15, 1, 0)) != 1 {
		t.Error("the hopper does not sleep in front of nothing")
	}
	c := s.l.Dim.NewColumn(geom.ChunkPos{X: 1})
	c.Status, c.LightValid = world.Full, true
	c.Set(0, 1, 0, s.state("chest"))
	c.PutEntity(&world.BlockEntity{Type: kind, Pos: p3(16, 1, 0)})
	if err := s.l.world.Add(c); err != nil {
		t.Fatal(err)
	}
	s.b.Attach(s.l.Level, c)
	if wait := s.until(60, "the item arrives", func() bool { return s.count(p3(16, 1, 0)) == 1 }); wait > 10 {
		t.Errorf("it takes %d ticks", wait)
	}
}

func TestSleepersOfChunksThatAreGone(t *testing.T) {
	s := newScene(t).floor()
	for x := int32(1); x < 30; x += 2 {
		s.put(p3(x, 1, 1), "hopper")
	}
	s.run(3)
	s.l.world.Remove(geom.ChunkPos{})
	s.run(sureEvery + 1)
	if n := len(s.l.tickers); n != 7 {
		t.Errorf("%d hoppers are left, want the 7 of the other chunk", n)
	}
	for p := range s.l.sleepers.at {
		if p.X < 16 {
			t.Errorf("somebody still waits at %v", p)
		}
	}
	(&yard{scene: s}).checkBeds()
}

// BenchmarkSleepers has hoppers as in storage rooms and farms, where they are idle.
func BenchmarkSleepers(b *testing.B) {
	for _, c := range []struct {
		name, above, below string
		others             int
	}{{"open", "", "", 20}, {"open below a herd", "", "", 600}, {"between chests", "chest", "barrel", 20}, {"below stone", "stone", "barrel", 20}} {
		b.Run(c.name, func(b *testing.B) {
			s := newScene(b).floor()
			for x := int32(-40); x < 40; x += 2 {
				for z := int32(-40); z < 40; z += 2 {
					if c.below != "" {
						s.put(p3(x, 1, z), c.below)
					}
					s.put(p3(x, 2, z), "hopper")
					if c.above != "" {
						s.put(p3(x, 3, z), c.above)
					}
				}
			}
			for i := range c.others { // others are around
				s.crowd.add("cow", geom.Vec3{X: float64(i%20*4 - 39), Y: float64(1 + i/20%3*9), Z: 1.5 - float64(i/60*4)})
			}
			for b.Loop() {
				s.crowd.store.Stir() // everybody walks
				s.l.world.Time++
				s.b.runBlockEntities(nil)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(s.l.tickers)), "ns/hopper")
		})
	}
}

// stockist is a plugin with a store of its own, that also closes slots.
type stockist struct {
	Quiet
	wants  Frequent
	said   []string
	store  map[bool]Inventory // by whether the hopper pulls; nil for none
	barred uint64
}

func (k *stockist) Wants() Frequent { return k.wants }

func (k *stockist) Searching(hopper Place, at *Place, pull, found bool) ([]Inventory, bool) {
	k.said = append(k.said, fmt.Sprint(hopper.Pos, at.Pos, pull, found))
	v, other := k.store[pull]
	if at.Stash = 0; v == nil {
		return nil, other
	}
	at.Stash = 7
	return []Inventory{v}, true
}

func (k *stockist) Offering(from, to Place, pull bool, barred *uint64) {
	k.said = append(k.said, fmt.Sprint(from.Pos, to.Pos, from.Stash, to.Stash, pull))
	*barred = k.barred
}

func TestPluginsGiveHoppersOtherContainers(t *testing.T) {
	k := &stockist{store: map[bool]Inventory{}}
	s := newScene(t, func(e *Env) { e.Listener = k }).floor()
	up, at, down := p3(0, 3, 0), p3(0, 2, 0), p3(0, 1, 0)
	s.put(at, "hopper[facing=down]")
	s.run(20) // it sleeps
	k.wants = Searches
	s.run(1)
	if want := []string{fmt.Sprint(at, up, true, false)}; !slices.Equal(k.said, want) {
		t.Errorf("a hopper without anything asks %q, want %q", k.said, want)
	}
	own := goods{}.Inventory(3)
	own.Set(1, s.item("stone", 2))
	k.store[true] = own
	s.run(9)
	if own.Get(1).Count != 0 || s.count(at) != 2 {
		t.Errorf("%d stones in the store of a plugin, %d in the hopper", own.Get(1).Count, s.count(at))
	}
	k.store[true], k.store[false] = nil, own
	s.put(down, "chest")
	s.put(up, "chest")
	s.stock(up, 0, "dirt", 5)
	s.run(17)
	if own.Get(0).Count != 2 || s.count(down) != 0 || s.count(up) != 5 {
		t.Errorf("%d stones in the store of a plugin, %d in the chest below, %d dirt above", own.Get(0).Count, s.count(down), s.count(up))
	}
	k.said = nil
	s.run(9)
	if want := fmt.Sprint(at, up, true, true); !slices.Contains(k.said, want) {
		t.Errorf("a hopper asks %q, want %q", k.said, want)
	}
	delete(k.store, true)
	delete(k.store, false)
	s.run(80)
	if s.count(down) != 5 || s.count(up) != 0 {
		t.Errorf("%d dirt arrives, %d is left without a wish of the plugin", s.count(down), s.count(up))
	}
}

func TestPluginsCloseSlotsToHoppers(t *testing.T) {
	k := &stockist{wants: Offers, barred: 1 | 1<<30}
	s := newScene(t, func(e *Env) { e.Listener = k }).floor()
	right, left, at := p3(0, 3, 0), p3(1, 3, 0), p3(0, 2, 0)
	s.put(at, "hopper[facing=down]")
	s.run(9)
	if len(k.said) != 0 {
		t.Errorf("a hopper without a source asks %q", k.said)
	}
	s.raw(right, "chest[facing=north,type=left]")
	s.raw(left, "chest[facing=north,type=right]")
	for _, p := range []pos{right, left} {
		s.l.ensureEntity(p, s.l.get(p))
	}
	first, second, double := s.l.halves(right, s.l.get(right))
	if !double {
		t.Fatal("no large chest")
	}
	s.run(9)
	if len(k.said) != 0 {
		t.Errorf("a hopper below an empty chest asks %q", k.said)
	}
	s.stock(first, 0, "stone", 1)
	s.stock(second, 3, "stone", 2) // the slot 30 of both
	s.run(20)
	if s.count(at) != 0 || s.count(first)+s.count(second) != 3 {
		t.Errorf("%d stones come out of closed slots", s.count(at))
	}
	if want := fmt.Sprint(right, at, 0, 0, true); len(k.said) == 0 || k.said[0] != want {
		t.Errorf("a hopper asks %q, want %q", k.said, want)
	}
	s.stock(second, 4, "dirt", 1)
	s.run(9)
	if s.count(at) != 1 || s.count(second) != 2 {
		t.Errorf("%d items come out of the only open slot, %d are left in its half", s.count(at), s.count(second))
	}
	k.barred = 0
	s.run(40)
	if s.count(at) != 4 {
		t.Errorf("%d items come out of open slots", s.count(at))
	}
}
