package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	golemPanic   = 3 // villagers that it takes when one of them is in panic
	golemGossip  = 5 // and when two of them talk
	golemCalls   = 100
	golemRested  = 24000 // ticks after it went to bed in which a villager wants a golem
	golemCallers = 10.0  // blocks around the one that calls
	golemSeen    = 16.0
	golemLooks   = 200
	golemKnown   = 600 // ticks that a villager remembers a golem
	golemTries   = 10
	golemSide    = 8
	golemHeight  = 6
	zombieDread  = 8.0

	golemMemory = "minecraft:golem_detected_recently"

	Guarding Reason = "VILLAGE_DEFENSE"
)

// lookout is what a villager knows about the iron golems of its village.
type lookout struct {
	golem int32 // ticks until it forgets that there is one
}

func (x *lookout) load(c *nbt.Compound) { x.golem = number(farmMemory(c, golemMemory), "ttl", 0) }

func (x *lookout) save(c *nbt.Compound) {
	var v *nbt.Compound
	if x.golem > 0 {
		v = nbt.NewCompound().PutBool("value", true).Put("ttl", int64(x.golem))
	}
	farmRemembers(c, golemMemory, v)
}

// looksOut lets a villager take notice of iron golems, and call for one when it is in panic.
func (x *Villager) looksOut(t *thought) {
	s := t.w.s
	if x.golem > 0 {
		x.golem--
	}
	if (t.e.Age+int32(t.e.ID))%golemLooks == 0 && t.closestOf(s.classes["IronGolem"], golemSeen, golemSeen, func(*entity.Entity, *Mob) bool { return true }) != nil {
		x.golem = golemKnown
	}
	if now := s.now(t.w.room.Level, t.e); now%golemCalls == 0 && x.wantsGolem(now) && (t.e.Age < t.m.scared || t.dreads()) {
		t.plan(deed{do: callsGolem})
	}
}

// wantsGolem reports whether a villager has slept in the last day and knows of no golem.
func (x *Villager) wantsGolem(now int64) bool {
	return x.slept != 0 && now < x.slept+golemRested && x.golem <= 0
}

// dreads reports whether a villager sees a monster that is close enough to be afraid of.
func (t *thought) dreads() bool {
	sees := func(class string, reach float64) bool {
		return t.closestOf(t.w.s.classes[class], reach, reach, func(o *entity.Entity, m *Mob) bool {
			return !contains(t.w.s.classes["ZombifiedPiglin"], o.Type) && !m.harmless() && between(o.Body.Pos, t.b.Pos) <= reach*reach && t.sees(o)
		}) != nil
	}
	return sees("Zombie", zombieDread) || slices.ContainsFunc(villagerScares[:], func(x scare) bool { return sees(x.class, x.reach) })
}

func callsGolem(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.callGolem(e, golemPanic) }

// callGolem lets an iron golem appear when enough villagers around one of them want it.
func (s *Entities) callGolem(e *entity.Entity, needed int) {
	r := s.roomOf(e)
	now, around := s.now(r.Level, e), []*Villager(nil)
	r.ents.InBox(entity.Grow(e.Body.Box(), golemCallers, golemCallers, golemCallers), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && !m.Dead() {
			if x, ok := m.Nature.(*Villager); ok {
				around = append(around, x)
			}
		}
		return true
	})
	willing := 0
	for _, x := range around {
		if x.wantsGolem(now) {
			willing++
		}
	}
	if x := villagerIn(e); x == nil || !x.wantsGolem(now) || willing < needed {
		return
	}
	kind := s.Types.ID("minecraft:iron_golem")
	at, ok := s.golemPlace(r, blockAt(e.Body.Pos), kind)
	if !ok || s.Spawn(r.Level, kind, at, Guarding) == nil {
		return
	}
	for _, x := range around {
		x.golem = golemKnown
	}
}

// golemPlace finds ground around a villager on which an iron golem can appear.
func (s *Entities) golemPlace(r *room, around geom.BlockPos, kind registry.ID) (geom.Vec3, bool) {
	for range golemTries {
		p := around
		p.X, p.Z = p.X+s.rand.Int32N(2*golemSide+1)-golemSide, p.Z+s.rand.Int32N(2*golemSide+1)-golemSide
		for p.Y += golemHeight; p.Y >= around.Y-golemHeight; p.Y-- {
			here, ok := r.Blocks.Get(p)
			below, loaded := r.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
			if !ok || !loaded {
				break
			}
			if x := &s.data.States[here]; x.Flags&(registry.Air|registry.Liquid) != 0 && s.bearsGolem(below) {
				if s.roomForGolem(r, p, below, kind) {
					return middle(p), true
				}
				break
			}
		}
	}
	return geom.Vec3{}, false
}

// bearsGolem reports whether a block counts as ground when a place for a golem is looked for.
func (s *Entities) bearsGolem(state registry.State) bool {
	x := &s.data.States[state]
	name := s.data.Blocks[x.Block].Key
	switch name {
	case "minecraft:cactus", "minecraft:conduit", "minecraft:ice", "minecraft:frosted_ice", "minecraft:tnt", "minecraft:glowstone", "minecraft:beacon", "minecraft:sea_lantern":
		return false
	}
	return x.Flags&registry.Solid != 0 && !strings.HasSuffix(string(name), "glass") && !strings.HasSuffix(string(name), "glass_pane") && !s.data.Tagged(blocks, "minecraft:leaves", x.Block)
}

// roomForGolem reports whether a block has a whole top and nothing but shallow water is above it. Walls beside the place do not matter.
func (s *Entities) roomForGolem(r *room, p geom.BlockPos, below registry.State, kind registry.ID) bool {
	if !r.set.LooseGolems && (s.data.States[below].Sturdy>>(3*uint(geom.Up))&1 == 0 || s.terrain.Top(below) != 1) {
		return false
	}
	for up := range int32(3) {
		state, _ := r.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y + up, Z: p.Z})
		x := &s.data.States[state]
		wet := s.data.Fluids[x.Fluid].Amount > 0 && (up > 0 || !s.data.Tagged("minecraft:fluid", "minecraft:water", s.data.Fluids[x.Fluid].Fluid))
		if wet || x.Flags&(registry.FullCollision|registry.SignalSource) != 0 || s.data.Tagged(blocks, "minecraft:prevent_mob_spawning_inside", x.Block) {
			return false
		}
	}
	free := true
	r.ents.InBox(s.sizeOf(kind).At(middle(p)), func(o *entity.Entity) bool {
		free = !hittable(o)
		return free
	})
	return free
}
