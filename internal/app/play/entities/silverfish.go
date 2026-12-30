package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Silverfish is what only silverfish have.
type Silverfish struct {
	homes *silverfishHomes
	wakes int32 // ticks until it calls the others out of their blocks, 0 for never
}

func (*Silverfish) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Silverfish) save(*Entities, *nbt.Compound)                 {}
func (*Silverfish) show(*Entities, *entity.Entity)                {}

const (
	silverfishDelay = 20 // ticks from a hit to the call
	silverfishSide  = 10 // blocks that others hear the call
	silverfishUp    = 5
	silverfishLast  = 2  // one of so many blocks that break is the last one
	silverfishIdle  = 10 // one of so many times it goes into a block instead of anywhere
	silverfishShy   = 5  // blocks from players where it does not appear

	silverfishWaker key.Key = "minecraft:always_triggers_silverfish"
)

// silverfishHomes are the blocks that silverfish live in, by the ones these look like, and the other way round.
type silverfishHomes struct {
	infested, hosts []registry.State // for each state, 0 for none
}

func newSilverfishHomes(d *registry.Data) *silverfishHomes {
	h := &silverfishHomes{make([]registry.State, len(d.States)), make([]registry.State, len(d.States))}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		name, _ := b.Extra["hostBlock"].(string)
		id := d.ID(blocks, key.Key(name))
		if id == registry.None {
			continue
		}
		for n := range min(b.Count(), d.Blocks[id].Count()) {
			host, home := d.Blocks[id].First+n, b.First+n
			h.infested[host], h.hosts[home] = home, host
		}
	}
	return h
}

func newSilverfish(homes *silverfishHomes) *species {
	k := monster("silverfish", []goal{strikesBack(1, true), silverfishHunts(2)}, []goal{
		staysAfloat(1), silverfishWakes(3), fights(4, 1, nil), silverfishHides(5),
	})
	k.light = true
	k.nature = func() nature { return &Silverfish{homes: homes} }
	k.wounded = silverfishHurts
	k.spawns = func(w *worker, d dice, at geom.BlockPos) bool {
		return inTheDark(w, d, at) && w.lonely(at, silverfishShy)
	}
	return k
}

// silverfishHunts makes it hunt the closest player, also behind walls.
func silverfishHunts(rank int8) goal {
	anybody := func(*thought, *Player) bool { return true }
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool { return t.picksPlayer(t.sight(), nil, anybody) }, stay: func(t *thought) bool {
		o, reach := t.prey(), t.sight()
		return o != nil && between(o.Body.Pos, t.b.Pos) <= reach*reach
	}, end: gives}
}

func silverfishHurts(s *Entities, _ *entity.Entity, m *Mob, h *Hit) {
	if x := m.Nature.(*Silverfish); x.wakes == 0 && (h.By != nil || h.Direct != nil || s.data.Tagged(damageTypes, silverfishWaker, h.Type)) {
		x.wakes = silverfishDelay
	}
}

// silverfishWakes calls the others some time after a hit that it has survived.
func silverfishWakes(rank int8) goal {
	waits := func(t *thought) bool { return t.m.Nature.(*Silverfish).wakes > 0 }
	return goal{name: "silverfish_wake_up_friends", rank: rank, each: true, begin: waits, stay: waits, run: func(t *thought) {
		if x := t.m.Nature.(*Silverfish); x.wakes > 0 {
			if x.wakes--; x.wakes == 0 {
				t.plan(deed{do: silverfishCalls})
			}
		}
	}}
}

func silverfishCalls(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, homes, here := s.roomOf(e), m.Nature.(*Silverfish).homes, blockAt(e.Body.Pos)
	var list []geom.BlockPos
	for x := int32(-silverfishSide); x <= silverfishSide; x++ {
		for z := int32(-silverfishSide); z <= silverfishSide; z++ {
			for y := int32(-silverfishUp); y <= silverfishUp; y++ {
				p := geom.BlockPos{X: here.X + x, Y: here.Y + y, Z: here.Z + z}
				if state, _ := r.Blocks.Get(p); homes.hosts[state] != 0 {
					list = append(list, p)
				}
			}
		}
	}
	s.rand.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	for _, p := range list {
		if s.silverfishLeaves(r, e, homes, p); !s.still(r, e, m) || s.rand.IntN(silverfishLast) == 0 {
			return
		}
	}
}

// silverfishLeaves breaks a block and lets out who lives in there. In a world that beings may not change the block only gets empty.
func (s *Entities) silverfishLeaves(r *room, e *entity.Entity, homes *silverfishHomes, p geom.BlockPos) {
	state, _ := r.Blocks.Get(p)
	host := homes.hosts[state]
	if host == 0 {
		return
	}
	if !s.rule(r.Level, "minecraft:mob_griefing") {
		s.change(e, p, host)
		return
	}
	if !s.change(e, p, 0) {
		return
	}
	s.happen(r.Level, p, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(state))
	if !s.rule(r.Level, "minecraft:block_drops") {
		return
	}
	if o := s.Spawn(r.Level, e.Type, geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y), Z: float64(p.Z) + 0.5}, Emerged); o != nil {
		s.emit(o, "SILVERFISH_MERGE_ANIM")
	}
}

var silverfishSides = [...]geom.BlockPos{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}}

// silverfishHides takes it around while it has nobody to hunt, until it goes into a block next to it.
func silverfishHides(rank int8) goal {
	g := stroll(rank, 1)
	g.name = "silverfish_merge_with_stone"
	strolls := g.begin
	g.begin = func(t *thought) bool {
		m := &t.m.mind
		if m.dice.below(silverfishIdle) == 0 {
			p, side := blockAt(t.b.Pos), silverfishSides[m.dice.below(int32(len(silverfishSides)))]
			p = geom.BlockPos{X: p.X + side.X, Y: p.Y + side.Y, Z: p.Z + side.Z}
			if state, _ := t.w.room.Blocks.Get(p); t.m.Nature.(*Silverfish).homes.infested[state] != 0 {
				t.plan(deed{do: silverfishMerges, at: middle(p)})
				return false
			}
		}
		return strolls(t)
	}
	return g
}

func silverfishMerges(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, p := s.roomOf(e), blockAt(d.at)
	state, _ := r.Blocks.Get(p)
	home := m.Nature.(*Silverfish).homes.infested[state]
	if home == 0 || !s.rule(r.Level, "minecraft:mob_griefing") || !s.env.Listener.Hiding(e, p) || !s.still(r, e, m) || !s.change(e, p, home) {
		return
	}
	s.emit(e, "SILVERFISH_MERGE_ANIM")
	s.Vanish(e)
}
