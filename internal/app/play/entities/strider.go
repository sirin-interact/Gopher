package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Strider is what only striders know. Others read whether it is cold, so only a deed changes that.
type Strider struct {
	cold   bool
	brings func(s *Entities, e *entity.Entity, m *Mob, d *deed) // who will ride on it
}

const (
	striderWarmth  key.Key = "minecraft:strider_warm_blocks"
	striderColdKey key.Key = "minecraft:suffocating"

	striderBabies  = 0.1      // share that comes with one on top
	striderPiglins = 1.0 / 30 // share that comes with a zombified piglin
	striderAlone   = 5023     // the version of data since which none does out of an egg or by a command

	// Start values.
	striderShivers = -0.34 // of its speed
	striderFloats  = 0.1   // blocks per tick up in lava
	striderSeeks   = 8     // blocks
	striderLooks   = 20    // one of so many looks for lava

	striderPanics  = 0 // places of goals in its list
	striderTempted = 2
)

func striderKind(warm *[]registry.State) *species {
	k := mountable(animal("strider", 1.65, 1.4, 1, "minecraft:strider_tempt_items"), nil)
	k.goals[1] = mountPanics(1, 1.65)
	k.goals = append(k.goals[1:5:5], append([]goal{striderSeeksLava(4, warm)}, k.goals[5:]...)...)
	k.skims, k.costs[path.Lava], k.costs[path.Water], k.costs[path.Fire], k.costs[path.NearFire] = true, 0, -1, 0, 0
	k.nature, k.uses, k.sound = func() nature { return &Strider{} }, striderUses, striderSound
	k.act = func(t *thought) { striderLives(t, *warm) }
	k.born = striderBorn
	k.spawns = func(w *worker, _ dice, at geom.BlockPos) bool {
		above, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y + 1, Z: at.Z})
		return w.s.data.States[above].Flags&registry.Air != 0
	}
	return k
}

func (*Strider) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Strider) save(*Entities, *nbt.Compound)                 {}

func (x *Strider) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Strider", "DATA_SUFFOCATING", x.cold)
}

func striderSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	switch {
	case sound != "ambient":
	case m.mind.goals>>striderPanics&1 != 0:
		return "minecraft:entity.strider.retreat", horseLoud, 1
	case m.mind.goals>>striderTempted&1 != 0:
		sound = "happy"
	}
	return key.Key("minecraft:entity.strider." + sound), 1, 1
}

func striderLives(t *thought, warm []registry.State) {
	x := t.m.Nature.(*Strider)
	if x.brings != nil {
		t.plan(deed{do: x.brings})
		x.brings = nil
	}
	if t.striderFreezes(warm) != x.cold {
		t.plan(deed{do: striderFeels})
	}
	if t.m.fluids.Water > 0 || t.w.s.rained(t.w.room, blockAt(t.b.Pos)) {
		t.hurt(drowning, waterDamage)
	}
	if t.m.fluids.Lava > 0 {
		t.b.Vel.Y = max(t.b.Vel.Y, striderFloats)
	}
}

// striderUses keeps the stick that steers a strider from being its meal.
func striderUses(s *Entities, c *click) (done, swings bool) {
	if !s.isItem(c.st, "minecraft:warped_fungus_on_a_stick") {
		return false, false
	}
	return true, s.interactWith(c.p, c.e, c.m, c.Touch)
}

// striderFreezes reports whether a strider is cold. One that rides is as warm as what it rides.
func (t *thought) striderFreezes(warm []registry.State) bool {
	if v := t.w.room.ents.ByID(t.e.Vehicle); v != nil {
		m, _ := v.Logic.(*Mob)
		if m == nil {
			return false
		}
		if x, ok := m.Nature.(*Strider); !ok {
			return false
		} else if t.w.s.modernMounts(t.e) {
			return x.cold
		}
	}
	return !t.striderWarm(t.b.Pos, warm) && !t.striderWarm(plus(t.b.Pos, geom.Vec3{Y: -sole}), warm)
}

func (t *thought) striderWarm(at geom.Vec3, warm []registry.State) bool {
	state, _ := t.w.room.Blocks.Get(blockAt(at))
	return isOne(warm, state)
}

func striderFeels(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Strider)
	if r := s.roomOf(e); !s.env.Listener.Shivering(e, !x.cold) || !s.still(r, e, m) {
		return
	}
	if x.cold = !x.cold; x.cold {
		m.Modify(s.known.speed, out.Modifier{Key: striderColdKey, Amount: striderShivers, Op: addBase}, true)
	} else {
		m.Unmodify(s.known.speed, striderColdKey)
	}
	x.show(s, e)
}

func striderBorn(s *Entities, _ *entity.Entity, m *Mob, b *birth) {
	x := m.Nature.(*Strider)
	switch {
	case b.why == Jockey:
	case (b.why == Naturally || s.data.Version.Data < striderAlone) && s.rand.Float64() < striderPiglins:
		x.brings = striderBringsPiglin
	case s.rand.Float64() < striderBabies:
		x.brings = striderBringsBaby
	}
}

func striderBringsPiglin(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if m.Baby() || len(e.Riders) > 0 {
		return
	}
	if m.Gear[Saddle].Count <= 0 {
		s.rearm(e, m, Saddle, s.one("minecraft:saddle"))
	}
	s.bringRider(e, "minecraft:zombified_piglin", s.one("minecraft:warped_fungus_on_a_stick"))
}

func striderBringsBaby(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if m.Baby() || len(e.Riders) > 0 {
		return
	}
	o, l := s.newMob(e.Type, e.Body.Pos), s.Level(e)
	s.finish(o, l, Jockey)
	s.SetGrowth(o, -childhood)
	if s.appear(o, l, Jockey) && alive(e) && alive(o) {
		s.Mount(o, e)
	}
}

// striderSeeksLava takes a strider on land to lava nearby.
func striderSeeksLava(rank int8, warm *[]registry.State) goal {
	return goal{name: "strider_go_to_lava", rank: rank, uses: walks, begin: func(t *thought) bool {
		if !t.m.Nature.(*Strider).cold || t.m.mind.dice.below(striderLooks) != 0 || !t.mayLook() {
			return false
		}
		at, ok := t.seek(striderSeeks, 2, *warm)
		return ok && t.leave(middle(t.w.paths.Surface(at)), 1)
	}, stay: walking, end: halts}
}
