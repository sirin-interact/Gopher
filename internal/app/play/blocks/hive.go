package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	hiveRoom   = 3   // bees
	hiveHums   = 200 // one of so many ticks
	hiveSweet  = 100 // one of so many bees brings twice as much honey
	hiveShuns  = 400 // ticks for which bees stay away from a hive that was broken in smoke
	hiveNight  = 4   // darkness from which on bees stay inside
	smokeRises = 5   // blocks
	hiveBorn   = 600 // ticks for which the first bees of a nest stay inside
)

// beesIn returns the bees inside of a hive, in the form in which they are saved.
func beesIn(e blockEntity) []any {
	if e == nil {
		return nil
	}
	if list, ok := e.Extra.List("bees"); ok && list.Kind == nbt.CompoundKind {
		return list.Items
	}
	return nil
}

// beesFly reports whether bees leave a hive by themselves now.
func (l *level) beesFly() bool {
	return !l.b.env.Sky.Raining(l.Level) && l.b.env.Sky.Darkness(l.Level) < hiveNight
}

func setBees(e blockEntity, bees []any) {
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	e.Extra.Put("bees", nbt.NewList(nbt.CompoundKind, bees...))
}

// EnterHive takes a bee into a hive for some ticks at least. It is false when there is no room, or a fire beside it.
func (b *Blocks) EnterHive(l *tick.Level, at geom.BlockPos, bee *nbt.Compound, stays int32) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(hive) || lvl.fireBeside(at) {
		return false
	}
	lvl.ensureEntity(at, s)
	e := lvl.entity(at)
	bees := beesIn(e)
	if e == nil || len(bees) >= hiveRoom {
		return false
	}
	setBees(e, append(bees, nbt.NewCompound().Put("entity_data", bee.Clone()).Put("min_ticks_in_hive", stays).Put("ticks_in_hive", int32(0))))
	lvl.touched(at)
	lvl.noiseAt(noise.BlockChange, at, nil, s)
	return true
}

// inhabit puts the first two or three bees into a nest that has grown with its tree. Each has been in there for a while.
func (l *level) inhabit(p pos) {
	e := l.entity(p)
	if e == nil || !l.kind(l.get(p)).is(hive) || len(beesIn(e)) > 0 {
		return
	}
	bees := make([]any, 2+l.b.rand.IntN(2))
	for i := range bees {
		bee := nbt.NewCompound().Put("id", "minecraft:bee")
		bees[i] = nbt.NewCompound().Put("entity_data", bee).Put("min_ticks_in_hive", int32(hiveBorn)).Put("ticks_in_hive", l.b.rand.Int32N(hiveBorn))
	}
	setBees(e, bees)
	l.touched(p)
}

// letOut lets a bee leave a hive, which takes it back when it has no room at any of the places.
func (l *level) letOut(e blockEntity, inside *nbt.Compound, angryAt being, places ...pos) bool {
	setBees(e, slices.DeleteFunc(slices.Clone(beesIn(e)), func(x any) bool { return x == any(inside) }))
	bee, _ := inside.Compound("entity_data")
	name, _ := bee.String("id")
	if !l.b.data.Tagged("minecraft:entity_type", "minecraft:beehive_inhabitors", l.b.entityNamed(key.Key(name))) {
		return true // items can hold anything
	}
	for _, at := range places {
		if l.b.env.Beings.LeaveHive(l.Level, at, bee, angryAt) {
			return true
		}
	}
	setBees(e, append(beesIn(e), inside))
	return false
}

// emptyHive lets all bees out, also at night. Those that a hive does not hold any more need no room in front of it.
func (l *level) emptyHive(p pos, s state, e blockEntity, angryAt being) {
	calm := l.smoky(p)
	if calm {
		angryAt = nil
	}
	for _, x := range beesIn(e) {
		inside := x.(*nbt.Compound)
		if bee, ok := inside.Compound("entity_data"); ok && calm {
			bee.Put("CannotEnterHiveTicks", int32(hiveShuns))
		}
		l.letOut(e, inside, angryAt, block.Next(p, l.b.table.Facing(s)), p)
	}
	l.changed(p)
}

func runHive(l *level, p pos, s state, e *world.BlockEntity) {
	bees := beesIn(e)
	if len(bees) == 0 {
		return
	}
	if l.oneIn(hiveHums) {
		l.sound(p, l.b.sounds.HiveHums, 1, 1, 0)
	}
	flies := l.beesFly()
	for _, x := range bees {
		inside := x.(*nbt.Compound)
		since, _ := inside.Int32("ticks_in_hive")
		stays, _ := inside.Int32("min_ticks_in_hive")
		inside.Put("ticks_in_hive", since+1)
		if since < stays || !flies {
			continue
		}
		bee, _ := inside.Compound("entity_data")
		if !l.letOut(e, inside, nil, block.Next(p, l.b.table.Facing(s))) {
			continue
		}
		l.changed(p)
		if nectar, _ := bee.Bool("HasNectar"); nectar {
			l.sweeten(p)
		}
	}
}

// sweeten adds the honey that a bee has made.
func (l *level) sweeten(p pos) {
	s, more := l.get(p), 1
	if !l.kind(s).is(hive) {
		return
	}
	if l.oneIn(hiveSweet) {
		more = 2
	}
	l.set(p, l.b.table.With(s, block.Honey, min(l.b.table.Get(s, block.Honey)+more, hiveFull)), notify)
}

// updateHive drives the bees out of a hive beside a fire.
func updateHive(l *level, p pos, s state, _ registry.ID, _ bool) {
	if len(beesIn(l.entity(p))) > 0 && l.fireBeside(p) {
		l.emptyHive(p, s, l.entity(p), nil)
	}
}

// dugHive makes the bees angry at a player, unless they stay in the item.
func dugHive(l *level, p pos, s state, broken *Broken, by Player) {
	if by == nil || by.Creative() || l.b.gentle(broken.Tool, "minecraft:prevents_bee_spawns_when_mining") {
		return
	}
	l.emptyHive(p, s, broken.Entity, by.Body())
	l.b.env.Beings.AngerBees(l.Level, p)
}

func blownHive(l *level, p pos, s state, broken *Broken) { l.emptyHive(p, s, broken.Entity, nil) }

func (l *level) fireBeside(p pos) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if l.kind(l.get(block.Next(p, side))).is(fire) {
			return true
		}
	}
	return false
}

// smoky reports whether the smoke of a campfire calms the bees at a place. A block right above the campfire lets it through.
func (l *level) smoky(p pos) bool {
	t := l.b.table
	smokes := func(p pos) bool { s := l.get(p); return l.kind(s).is(campfire) && t.Is(s, block.Lit) }
	for range smokeRises {
		if p = block.Next(p, geom.Down); smokes(p) {
			return true
		}
		if slices.ContainsFunc(t.Walls(l.get(p)), func(w geom.AABB) bool { return w.Min.X < 0.5 && w.Max.X > 0.5 && w.Min.Z < 0.5 && w.Max.Z > 0.5 }) {
			return smokes(block.Next(p, geom.Down))
		}
	}
	return false
}
