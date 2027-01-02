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
	smokeRises = 5   // blocks
	hiveBorn   = 600 // ticks for which the first bees of a nest stay inside
	hiveAgain  = 300 // ticks between two tries of a patient bee
	hiveGuides = 0.9 // chance that a bee without a flower gets that of its hive
)

// hiveForgets names what a hive does not keep of a bee.
var hiveForgets = [...]string{"Air", "Brain", "CanPickUpLoot", "CannotEnterHiveTicks", "CropsGrownSincePollination", "DeathTime", "FallFlying", "Fire", "HurtByTimestamp", "HurtTime",
	"LeftHanded", "Motion", "NoGravity", "OnGround", "PortalCooldown", "Pos", "Rotation", "TicksSincePollination", "UUID", "drop_chances", "equipment", "fall_distance", "hive_pos"}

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

// readBees leaves out the bees of a command that lack a known kind or their times, and writes the kinds of the others in full.
func (b *Blocks) readBees(saved *nbt.Compound) {
	list, ok := saved.List("bees")
	if !ok || list.Kind != nbt.CompoundKind {
		return
	}
	bees := make([]any, 0, len(list.Items))
	for _, x := range list.Items {
		inside := x.(*nbt.Compound)
		bee, _ := inside.Compound("entity_data")
		name, _ := bee.String("id")
		id := key.Full(name)
		_, waits := inside.Int32("ticks_in_hive")
		_, stays := inside.Int32("min_ticks_in_hive")
		if !waits || !stays || b.entityNamed(id) == registry.None {
			continue
		}
		bee.Put("id", string(id))
		bees = append(bees, inside)
	}
	saved.Put("bees", nbt.NewList(nbt.CompoundKind, bees...))
}

// roomIn is how many bees a hive takes in, which plugins can change.
func roomIn(e blockEntity) int {
	if room, ok := e.Extra.Int32("Gopher.MaxEntities"); ok {
		return int(room)
	}
	return hiveRoom
}

// beesFly reports whether bees leave the hive at p by themselves now.
func (l *level) beesFly(p pos) bool { return !l.grants(l.b.says.hives, p) }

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
	if e == nil || len(bees) >= roomIn(e) {
		return false
	}
	bee = bee.Clone()
	for _, name := range hiveForgets {
		bee.Delete(name)
	}
	setBees(e, append(bees, nbt.NewCompound().Put("entity_data", bee).Put("min_ticks_in_hive", stays).Put("ticks_in_hive", int32(0))))
	if flower, ok := bee.Get("flower_pos"); ok {
		e.Extra.Put("flower_pos", flower)
	}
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

const agesLock = 775 // first protocol in which the young can be kept from growing up

// outOf returns a bee as it leaves its hive.
func (l *level) outOf(p pos, e blockEntity, inside, bee *nbt.Compound) *nbt.Compound {
	bee = bee.Clone().Put("hive_pos", []int32{p.X, p.Y, p.Z})
	since, _ := inside.Int32("ticks_in_hive")
	age, _ := bee.Int32("Age")
	love, _ := bee.Int32("InLove")
	switch locked, _ := bee.Bool("AgeLocked"); {
	case locked && l.b.data.Version.Protocol >= agesLock:
	case age < 0:
		age = min(age+since, 0)
	default:
		age = max(age-since, 0)
	}
	bee.Put("Age", age).Put("InLove", max(love-since, 0))
	if _, own := bee.Get("flower_pos"); !own && l.b.rand.Float32() < hiveGuides {
		if flower, ok := e.Extra.Get("flower_pos"); ok {
			bee.Put("flower_pos", flower)
		}
	}
	return bee
}

// letOut lets a bee leave a hive at p through a place, which takes it back when it has no room there or somebody objects. One that has worked leaves its nectar.
func (l *level) letOut(p pos, e blockEntity, inside *nbt.Compound, worked bool, angryAt being, door pos) bool {
	if !slices.Contains(beesIn(e), any(inside)) { // the one before has made the others leave
		return true
	}
	setBees(e, slices.DeleteFunc(slices.Clone(beesIn(e)), func(x any) bool { return x == any(inside) }))
	bee, _ := inside.Compound("entity_data")
	name, _ := bee.String("id")
	if !l.b.data.Tagged("minecraft:entity_type", "minecraft:beehive_inhabitors", l.b.entityNamed(key.Full(name))) {
		return true // items can hold anything
	}
	bee = l.outOf(p, e, inside, bee)
	if worked {
		bee.PutBool("HasNectar", false)
	}
	if l.b.env.Beings.LeaveHive(l.Level, door, bee, angryAt) {
		return true
	}
	setBees(e, append(beesIn(e), inside))
	return false
}

// emptyHive lets all bees out, also at night. When something solid is in front, they come out where the hive is, even if it still stands.
func (l *level) emptyHive(p pos, s state, e blockEntity, angryAt being) {
	door := block.Next(p, l.b.table.Facing(s))
	if !l.loaded(door) || len(l.b.table.Walls(l.get(door))) > 0 {
		door = p
	}
	for _, x := range beesIn(e) {
		l.letOut(p, e, x.(*nbt.Compound), false, angryAt, door)
	}
	l.changed(p)
}

// tapHive takes the honey out of a hive for a dispenser. The bees come out calmly, unless they would stay at home anyway.
func (l *level) tapHive(p pos, s state) {
	if !l.swap(p, s, l.b.table.With(s, block.Honey, 0), notify) {
		return
	}
	e := l.entity(p)
	if !l.beesFly(p) {
		return
	}
	for _, x := range beesIn(e) {
		l.letOut(p, e, x.(*nbt.Compound), false, nil, block.Next(p, l.b.table.Facing(s)))
	}
	l.changed(p)
}

func runHive(l *level, p pos, s state, e *world.BlockEntity) {
	bees := beesIn(e)
	if len(bees) == 0 {
		l.waitForChange()
		return
	}
	if l.oneIn(hiveHums) {
		l.sound(p, l.b.sounds.HiveHums, 1, 1, 0)
	}
	flies, asked := false, false
	for _, x := range bees {
		inside := x.(*nbt.Compound)
		since, _ := inside.Int32("ticks_in_hive")
		stays, _ := inside.Int32("min_ticks_in_hive")
		inside.Put("ticks_in_hive", since+1)
		if since > stays && !asked {
			flies, asked = l.beesFly(p), true
		}
		if since <= stays || !flies || l.settings.PatientBees && (since-stays)%hiveAgain != 1 {
			continue
		}
		bee, _ := inside.Compound("entity_data")
		nectar, _ := bee.Bool("HasNectar")
		left := l.letOut(p, e, inside, true, nil, block.Next(p, l.b.table.Facing(s)))
		if l.entity(p) != e {
			return // whoever is still inside goes with the hive
		}
		if !left {
			continue
		}
		if l.changed(p); nectar {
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

// dugHive makes the bees angry at a player, unless they stay in the item. Smoke only keeps those inside from looking for a hive at once.
func dugHive(l *level, p pos, s state, broken *Broken, by Player) {
	if by == nil || by.Creative() || l.b.gentle(broken.Tool, "minecraft:prevents_bee_spawns_when_mining") {
		return
	}
	if l.smoky(p) {
		for _, x := range beesIn(broken.Entity) {
			if bee, ok := x.(*nbt.Compound).Compound("entity_data"); ok {
				bee.Put("CannotEnterHiveTicks", int32(hiveShuns))
			}
		}
	}
	l.emptyHive(p, s, broken.Entity, by.Body())
	l.b.env.Beings.AngerBees(l.Level, p)
}

func blownHive(l *level, p pos, s state, broken *Broken) {
	l.emptyHive(p, s, broken.Entity, nil)
	l.b.env.Beings.AngerBees(l.Level, p)
}

// burns reports whether there is a fire at a place, and none of souls.
func (l *level) burns(p pos) bool { return l.kind(l.get(p)) == l.kind(l.b.known.fire) }

func (l *level) fireBeside(p pos) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if l.burns(block.Next(p, side)) {
			return true
		}
	}
	return false
}

// smoky reports whether the smoke of a campfire, or of a fire right below, calms the bees at a place. Nothing halfway keeps it off.
func (l *level) smoky(p pos) bool {
	if l.burns(block.Next(p, geom.Down)) {
		return true
	}
	for range smokeRises {
		p = block.Next(p, geom.Down)
		if s := l.get(p); l.kind(s).is(campfire) && l.b.table.Is(s, block.Lit) {
			return true
		}
	}
	return false
}
