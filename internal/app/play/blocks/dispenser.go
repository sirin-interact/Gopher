package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	dispenserDelay = 4
	equips         = "equip"
	brushes        = "brush_armadillo"
	shoots         = "shoot_projectile"
	quietBottles   = 5023 // the last version of data in which a dispenser that fills a bottle, also out of a hive, only clicks
	inserts        = "insert_into_container"
	droppers       = "minecraft:dropper" // what droppers do with every item
)

func updateDispenser(l *level, p pos, s state, _ registry.ID, _ bool) {
	l.trigger(p, s, l.powered(p) || l.powered(block.Next(p, geom.Up)), 0)
}

// trigger lets a block work once for every new signal.
func (l *level) trigger(p pos, s state, fed bool, how change) {
	on := l.b.table.Is(s, block.Triggered)
	switch {
	case fed && !on:
		l.schedule(p, s, dispenserDelay)
		l.set(p, l.b.table.Put(s, block.Triggered, true), how)
	case !fed && on:
		l.set(p, l.b.table.Put(s, block.Triggered, false), how)
	}
}

// chosenSlot picks one of the filled slots of a dispenser at random. It returns -1 without one, or when a listener does not want it.
func (l *level) chosenSlot(p pos, s state, v Inventory) int {
	slot, n := -1, 0
	for i := range v.Len() {
		if !empty(v.Get(i)) {
			if n++; l.oneIn(n) {
				slot = i
			}
		}
	}
	if slot < 0 {
		if l.b.env.Listener.Missing(l.place(p, s)) {
			l.happen(p, "SOUND_DISPENSER_FAIL", 0, 0)
		}
		return -1
	}
	if x := v.Get(slot); !l.b.env.Listener.Choosing(l.place(p, s), slot, x) || l.get(p) != s || !item.Equal(v.Get(slot), x) {
		return -1
	}
	return slot
}

func tickDispenser(l *level, p pos, s state) {
	d := l.storageAt(p)
	if d == nil {
		return
	}
	if slot := l.chosenSlot(p, s, d.Inventory); slot >= 0 {
		l.dispense(p, s, d, slot, l.b.dispenses)
	}
}

func (b *Blocks) dispenses(s item.Stack) *registry.Dispense {
	if how := b.env.Items.Dispense(s); how != nil {
		return how
	}
	return &onlyDrops
}

func tickDropper(l *level, p pos, s state) {
	d := l.storageAt(p)
	if d == nil {
		return
	}
	slot := l.chosenSlot(p, s, d.Inventory)
	if slot < 0 {
		return
	}
	how := l.b.env.Items.Behaviour(droppers)
	if how == nil {
		how = &insertsOrDrops
	}
	if len(how.Kinds) > 0 && how.Kinds[0] == inserts && l.insertInto(p, s, Port{Inventory: d.Inventory, Index: slot}) {
		return
	}
	l.dispense(p, s, d, slot, func(item.Stack) *registry.Dispense { return how })
}

var (
	onlyDrops      = registry.Dispense{Kinds: []string{"drop_item"}}
	insertsOrDrops = registry.Dispense{Kinds: []string{inserts, "drop_item"}}
)

// insertInto moves an item into the container in front. It is false without one, and true when the item has no room there.
func (l *level) insertInto(p pos, s state, from Port) bool {
	way := l.b.table.Facing(s)
	at := block.Next(p, way)
	to, whose := l.reach(nil, at, block.Opposite(way))
	if len(to) == 0 {
		return false
	}
	next := l.emptyHopper(at)
	if l.moveOne([]Port{from}, l.place(p, s), to, whose, false) {
		l.pause(next)
	}
	return true
}

// dispense uses one item of a slot. how tells what the version does with an item.
func (l *level) dispense(p pos, s state, d *Storage, slot int, how func(item.Stack) *registry.Dispense) {
	single := d.Inventory.Get(slot).WithCount(1)
	used := &dispensing{l: l, at: p, state: s, way: l.b.table.Facing(s)}
	used.speed = used.throwSpeed()
	given := single
	var onto being
	if slices.Contains(how(single).Kinds, equips) {
		onto = l.b.env.Beings.Wearer(l.place(p, s), used.way, single)
	}
	allowed := l.b.env.Listener.Dispensing(l.place(p, s), onto, &given, &used.speed)
	// The listener may have changed the content or taken the block away.
	if given.Count = min(given.Count, 1); !allowed || empty(given) || l.get(p) != s || !item.Same(d.Inventory.Get(slot), single) {
		return
	}
	d.Inventory.Take(slot, 1) // before others hear of its use, because they may break the block
	used.stack, used.info = given, how(given)
	works := false
	all := used.info
	for i, kind := range all.Kinds {
		used.info = all.Step(i)
		do, ok := dispensers[kind]
		if !ok {
			do = (*dispensing).byBeing
			used.kind = kind
		}
		if works = do(used); works {
			break
		}
	}
	if !works {
		used.sound(false)
	}
	left := used.stack
	switch replaced := !item.Same(given, single); {
	case replaced && item.Equal(used.stack, given):
		left = single
	case replaced:
		left = item.Stack{}
	}
	if left = d.Inventory.Put(slot, left); !empty(left) && !insert(allPorts(nil, d.Inventory, nil), left) {
		used.throw(left)
	}
}

// dispensing is one use of a dispenser.
type dispensing struct {
	l     *level
	at    pos
	state state
	way   face
	kind  string
	stack item.Stack // a single item, or what is left of it
	info  *registry.Dispense
	speed geom.Vec3 // of what is thrown
}

func (d *dispensing) front() pos { return block.Next(d.at, d.way) }

// spend uses up the item. left is what remains of it, such as an empty bucket.
func (d *dispensing) spend(left item.Stack) { d.stack = left }

func (d *dispensing) sound(ok bool) {
	name := "SOUND_DISPENSER_DISPENSE"
	if !ok {
		name = "SOUND_DISPENSER_FAIL"
	}
	d.l.happen(d.at, name, 0, 0)
	d.smoke()
}

func (d *dispensing) smoke() { d.l.happen(d.at, "PARTICLES_SHOOT_SMOKE", int32(d.way), 0) }

const launched = "SOUND_DISPENSER_PROJECTILE_LAUNCH"

// older tells versions that have an event for the launch. The others name most sounds of dispensers themselves.
func (d *dispensing) older() bool {
	_, ok := d.l.b.data.LevelEvents[launched]
	return ok
}

// launch lets everybody hear and see that something flies away.
func (d *dispensing) launch() {
	b, id := d.l.b, d.info.Sound
	at, to := block.Middle(d.at), block.Toward(d.way)
	at = geom.Vec3{X: at.X + to.X/2, Y: at.Y + to.Y/2, Z: at.Z + to.Z/2}
	if d.info.Heard != nil {
		volume, pitch := d.info.Heard(b.rand)
		d.l.hear(at, id, d.info.SoundName, d.info.SoundRange, volume, pitch, 0)
		d.smoke()
		return
	}
	name := b.data.Reg["minecraft:sound_event"].Key(id)
	event, volume, pitch := launched, float32(1), float32(1.2)
	switch name {
	case "minecraft:entity.blaze.shoot":
		event, volume, pitch = "SOUND_BLAZE_FIREBALL", 2, 0.8+b.rand.Float32()*0.4
	case "minecraft:entity.firework_rocket.shoot":
		event = "SOUND_FIREWORK_SHOOT"
	case "minecraft:entity.wind_charge.throw":
		event, volume, pitch = "SOUND_WIND_CHARGE_SHOOT", 0.5, 0.4/(b.rand.Float32()*0.4+0.8)
	default:
		id = b.sounds.Launch
	}
	if d.older() {
		d.l.happen(d.at, event, 0, 0)
	} else {
		d.l.soundAt(at, id, volume, pitch, 0)
	}
	d.smoke()
}

// dispensers are the kinds that have to do with blocks. Everything else is the business of entities.
var dispensers = map[string]func(*dispensing) bool{
	"drop_item":             (*dispensing).drop,
	"empty_bucket":          (*dispensing).emptyBucket,
	"fill_bucket":           (*dispensing).fillBucket,
	"fill_bottle":           (*dispensing).fillBottle,
	"ignite":                (*dispensing).ignite,
	"grow_plant":            (*dispensing).growPlant,
	"spawn_tnt":             (*dispensing).spawnTnt,
	"place_block":           (*dispensing).placeBlock,
	"charge_respawn_anchor": (*dispensing).chargeAnchor,
	"transform_block":       (*dispensing).transform,
	"shear":                 (*dispensing).shear,
	"convert_to_mud":        (*dispensing).moisten,
	inserts:                 (*dispensing).insert,

	"spawn_golem_from_carved_pumpkin": (*dispensing).crown,
}

// insert puts the item into the container in front, without a sound.
func (d *dispensing) insert() bool {
	hand := d.l.b.env.Goods.Inventory(1)
	hand.Put(0, d.stack)
	if !d.l.insertInto(d.at, d.state, Port{Inventory: hand}) {
		return false
	}
	d.stack = hand.Get(0)
	return true
}

// shear takes the combs out of a hive, or the wool and the like off a being.
func (d *dispensing) shear() bool {
	if !d.l.combs(d.front(), d.stack) {
		d.kind = "shear"
		return d.byBeing()
	}
	d.stack = d.l.b.env.Items.Worn(d.stack, d.l.b.env.Items.Wear(d.stack, 1))
	d.sound(true)
	return true
}

// moisten pours a bottle of water on soil.
func (d *dispensing) moisten() bool {
	if !d.l.b.env.Items.IsWater(d.stack) || !d.l.muddy(d.front(), nil, nil) {
		return false
	}
	corner := geom.Vec3{X: float64(d.at.X), Y: float64(d.at.Y) + 1, Z: float64(d.at.Z)}
	for range 5 { // above the dispenser, not the mud
		d.l.smoke(geom.Vec3{X: corner.X + d.l.b.rand.Float64(), Y: corner.Y, Z: corner.Z + d.l.b.rand.Float64()}, "splash", 1, 0, 1)
	}
	d.l.sound(d.at, d.l.b.sounds.BottleEmpty, 1, 1, 0)
	d.spend(one(d.l.b.known.bottle))
	d.sound(true)
	return true
}

// crown gives a golem its head.
func (d *dispensing) crown() bool {
	l, at := d.l, d.front()
	g, ok := l.torsoAt(at)
	head := l.b.known.carved
	if !ok || head == block.Air || !l.air(at) || l.b.entityNamed(g.kind) == registry.None || !l.set(at, head, notify) {
		return false
	}
	l.noiseAt(noise.BlockPlace, at, nil, head)
	d.spend(item.Stack{})
	d.sound(true)
	return true
}

func (d *dispensing) byBeing() bool {
	left, ok := d.l.b.env.Beings.Dispense(d.l.place(d.at, d.state), d.way, d.kind, d.stack, d.info)
	if !ok {
		d.l.b.brushFailed = d.l.b.brushFailed || d.kind == brushes
		return false
	}
	d.stack = left
	switch d.kind {
	case shoots:
		d.launch()
	case "ignite":
		d.struck()
	case brushes:
		d.sound(!d.older() || !d.l.b.brushFailed)
	default:
		d.sound(true)
	}
	return true
}

func (d *dispensing) drop() bool {
	d.throw(d.stack)
	d.sound(true)
	d.spend(item.Stack{})
	return true
}

func (d *dispensing) throwSpeed() geom.Vec3 {
	to, r := block.Toward(d.way), d.l.b.rand
	force := r.Float64()*0.1 + 0.2
	spread := func(v float64) float64 { return v + (r.Float64()-r.Float64())*0.0172275*6 }
	return geom.Vec3{X: spread(to.X * force), Y: spread(0.2), Z: spread(to.Z * force)}
}

func (d *dispensing) throw(s item.Stack) {
	to, at := block.Toward(d.way), block.Middle(d.at)
	at = geom.Vec3{X: at.X + 0.7*to.X, Y: at.Y + 0.7*to.Y, Z: at.Z + 0.7*to.Z}
	if block.Horizontal(d.way) {
		at.Y -= 0.15625
	} else {
		at.Y -= 0.125
	}
	d.l.b.env.Beings.Throw(d.l.Level, at, d.speed, s)
}

func (d *dispensing) emptyBucket() bool {
	k := &d.l.b.known
	fluid := block.Air
	switch d.stack.Item {
	case k.waterBucket:
		fluid = k.water
	case k.lavaBucket:
		fluid = k.lava
	case k.snowBucket:
		if !d.l.air(d.front()) || !d.l.set(d.front(), d.l.b.kinds[d.l.b.blockOf(d.stack)].base, notify) {
			return false
		}
		d.l.sound(d.front(), d.l.b.sounds.BucketEmptySnow, 1, 1, 0)
		d.l.noiseAt(noise.BlockPlace, d.front(), nil, 0)
	default:
		if d.l.b.data.InBucket(d.stack.Item) == registry.None {
			return false
		}
		fluid = k.water
	}
	if fluid != block.Air && (!d.l.inside(d.front()) || !d.l.empty(d.front(), fluid, &d.stack, nil)) {
		return false
	}
	d.spend(one(k.bucket))
	d.sound(true)
	return true
}

func (d *dispensing) fillBucket() bool {
	l, t, k := d.l, d.l.b.table, &d.l.b.known
	s := l.get(d.front())
	full, sound := k.waterBucket, l.b.sounds.BucketFill
	switch {
	case l.kind(s).is(powderSnow):
		full, sound = k.snowBucket, l.b.sounds.BucketFillSnow
	case !l.scooped(s):
		return false
	case t.Liquid(s) == block.Lava:
		full, sound = k.lavaBucket, l.b.sounds.BucketFillLava
	}
	rest := block.Air
	if t.Is(s, block.Waterlogged) {
		rest = t.Put(s, block.Waterlogged, false)
	}
	l.set(d.front(), rest, notify)
	l.noiseAt(noise.FluidPickup, d.front(), nil, 0)
	if full == k.snowBucket {
		l.b.showBreak(l, d.front(), s, 0)
	}
	if !d.older() {
		l.sound(d.front(), sound, 1, 1, 0)
	}
	d.spend(one(full))
	d.sound(true)
	return true
}

func (d *dispensing) fillBottle() bool {
	l, t := d.l, d.l.b.table
	s := l.get(d.front())
	switch {
	case l.kind(s).is(hive) && t.Get(s, block.Honey) == hiveFull:
		l.tapHive(d.front(), s)
		d.spend(one(l.b.known.honeyBottle))
	case t.Liquid(s) == block.Water:
		d.spend(l.b.env.Items.Bottled())
	default:
		return false
	}
	if l.b.data.Version.Data <= quietBottles {
		d.sound(true)
		return true
	}
	at, to := block.Middle(d.at), block.Toward(d.way)
	l.soundAt(geom.Vec3{X: at.X + to.X/2, Y: at.Y + to.Y/2, Z: at.Z + to.Z/2}, l.b.sounds.BottleFill, 1, 1, 0)
	d.smoke()
	return true
}

// wasteful tells 26.2 and 26.3, where flint and steel wears and clicks as if it had lit something, whatever is there.
func (d *dispensing) wasteful() bool {
	return d.older() && d.l.b.entityNamed("minecraft:sulfur_cube") != registry.None
}

func (d *dispensing) ignite() bool {
	if d.kind = "ignite"; d.byBeing() {
		return true
	}
	l, t := d.l, d.l.b.table
	at := d.front()
	s := l.get(at)
	ok := true
	switch fire := l.fireAt(at); {
	case l.kind(s).is(explosive):
		if ok = l.lights(at, s, FuseByDispenser, nil, d.at) && l.prime(at, nil, primeFuse); ok {
			l.set(at, block.Air, notify)
		}
	case l.kind(s).is(burnable) && !t.Is(s, block.Lit) && !t.Is(s, block.Waterlogged):
		l.set(at, t.Put(s, block.Lit, true), notify)
		l.noiseAt(noise.BlockChange, at, nil, s)
	case t.Any(s, registry.Air) && (l.kind(fire).stands(l, at, fire) || l.portalFits(at, block.Right(d.way))):
		if ok = l.b.env.Listener.Igniting(l.place(at, s), ByFlint, nil, d.at) && l.get(at) == s; ok {
			l.set(at, fire, notify)
			l.noiseAt(noise.BlockPlace, at, nil, fire)
		}
	default:
		ok = d.wasteful()
	}
	if !ok {
		return false
	}
	d.stack = l.b.env.Items.Worn(d.stack, l.b.env.Items.Wear(d.stack, 1))
	d.struck()
	return true
}

// struck is how flint and steel sounds that has worked.
func (d *dispensing) struck() {
	if d.older() {
		d.sound(true)
		return
	}
	d.l.sound(d.front(), d.l.b.sounds.FlintUse, 1, d.l.b.rand.Float32()*0.4+0.8, 0)
	d.smoke()
}

func (d *dispensing) growPlant() bool {
	at := d.front()
	ok := d.l.fertilize(at, feeder{})
	if !ok && d.l.feedWater(at, noFace, feeder{}) {
		d.l.happen(at, "PARTICLES_AND_SOUND_PLANT_GROWTH", 15, 0)
		ok = true
	}
	if !ok {
		return false
	}
	d.spend(item.Stack{})
	d.sound(true)
	return true
}

func (d *dispensing) spawnTnt() bool {
	if !d.l.prime(d.front(), nil, primeFuse) {
		return false
	}
	d.spend(item.Stack{})
	d.sound(true)
	return true
}

// steep is how a dispenser looks at the place of a block: down, and along its way.
const steep = 60

// placing makes a dispenser choose the state of a block like a player who looks along its way. One that points up or down looks north.
func (d *dispensing) placing(at pos) *placing {
	c := &placing{at: at, side: geom.Up, cursor: geom.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, look: geom.Rot{Yaw: 180, Pitch: steep}, stack: d.stack, replacing: true}
	if d.l.air(block.Next(at, geom.Down)) {
		c.side = d.way
	}
	if block.Horizontal(d.way) {
		c.look.Yaw = yawOf(d.way)
	} else if id := d.l.b.blockOf(d.stack); d.l.b.table.Has(d.l.b.table.Default(id), block.Rotation) {
		c.look.Yaw = -90
	}
	c.faced = c.look.Yaw
	return c
}

func (d *dispensing) placeBlock() bool {
	l := d.l
	at := d.front()
	c := d.placing(at)
	if l.b.blockOf(d.stack) <= 0 || !l.givesWay(at, c) {
		return false
	}
	s, ok := l.choose(c, d.stack.Item)
	if !ok || s == block.Air {
		return false
	}
	if s = l.b.marked(s, d.stack); !l.free(at, s) || !l.setWith(at, s, notify, func() { l.imprint(at, d.stack, nil) }) {
		return false
	}
	if now := l.get(at); l.kind(now) == l.kind(s) && l.kind(now).followed != nil {
		l.kind(now).followed(l, at, now, c)
	}
	l.ownSound(at, s, placeSound, 0)
	l.noiseAt(noise.BlockPlace, at, nil, s)
	d.spend(item.Stack{})
	d.sound(true)
	return true
}

func (d *dispensing) chargeAnchor() bool {
	at := d.front()
	s := d.l.get(at)
	if !d.l.kind(s).is(anchor) {
		return false
	}
	if d.l.b.table.Get(s, block.Charges) >= 4 {
		d.sound(false)
		return true
	}
	d.l.set(at, d.l.b.table.With(s, block.Charges, d.l.b.table.Get(s, block.Charges)+1), notify)
	d.l.noiseAt(noise.BlockChange, at, nil, s)
	d.l.sound(at, d.l.b.sounds.AnchorCharge, 1, 1, 0)
	d.spend(item.Stack{})
	d.sound(true)
	return true
}

func (d *dispensing) transform() bool {
	l, at, items := d.l, d.front(), d.l.b.env.Items
	name := string(d.info.Transformer)
	if name == "" {
		name = items.Transformer(d.stack)
	}
	side := block.Opposite(d.way)
	t, next := l.chosen(l.b.changes(name), at, side)
	if t == nil {
		return false
	}
	l.turnInto(at, next, t, d.stack, side, nil)
	if !d.older() {
		l.noiseAt(noise.BlockChange, at, nil, next)
	}
	if items.StackSize(d.stack) == 1 {
		d.stack = items.Worn(d.stack, items.Wear(d.stack, t.Damage))
	} else if t.ConsumesItem {
		d.spend(item.Stack{})
	}
	d.sound(true)
	return true
}
