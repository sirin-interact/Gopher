package blocks

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// --- food on campfires ----------------------------------------------------------------------------------------------

const (
	grillSlots = 4
	coolsBy    = 2 // ticks of cooking that a cold campfire takes back in a tick
)

// grill is the data of a campfire.
type grill struct {
	food         Inventory
	done, needed [grillSlots]int32
	stopped      [grillSlots]bool // by a plugin
}

func newGrill(l *level, _ pos, _ state) entityData {
	if l.b.env.Goods == nil {
		return &plainData{}
	}
	return &grill{food: l.b.env.Goods.Inventory(grillSlots)}
}

func readGrill(b *Blocks, saved *nbt.Compound) entityData {
	if b.env.Goods == nil {
		return &plainData{}
	}
	g := &grill{food: b.env.Goods.Inventory(grillSlots)}
	items, _ := saved.List("Items")
	g.food.Read(items)
	for name, into := range map[string]*[grillSlots]int32{"CookingTimes": &g.done, "CookingTotalTimes": &g.needed} {
		v, _ := saved.Get(name)
		times, _ := v.([]int32)
		copy(into[:], times)
	}
	v, _ := saved.Get(savedStopped)
	stopped, _ := v.([]int32)
	for i := range min(len(stopped), grillSlots) {
		g.stopped[i] = stopped[i] != 0
	}
	return g
}

func (g *grill) Save(into *nbt.Compound) {
	into.Put("Items", g.food.Write()).Put("CookingTimes", append([]int32{}, g.done[:]...)).Put("CookingTotalTimes", append([]int32{}, g.needed[:]...))
	into.Delete(savedStopped)
	if g.stopped != ([grillSlots]bool{}) {
		list := make([]int32, grillSlots)
		for i, on := range g.stopped {
			if on {
				list[i] = 1
			}
		}
		into.Put(savedStopped, list)
	}
}

const savedStopped = "Gopher.CookingDisabled"

func (g *grill) ClientData() *nbt.Compound { return nbt.NewCompound().Put("Items", g.food.Write()) }

func useCampfireWith(l *level, p pos, s state, c *Click) result {
	if l.b.data.Version.Protocol >= newTools && l.b.table.Is(s, block.Lit) && l.b.isTool(c.Stack.Item, "douses_campfires") {
		return l.smother(p, s, c)
	}
	e := l.entity(p)
	if e == nil {
		return passed
	}
	g, ok := e.Data.(*grill)
	if !ok {
		return passed
	}
	_, ticks, recipe, ok := l.b.env.Goods.Roast(c.Stack)
	if !ok {
		return passed
	}
	for i := range grillSlots {
		if empty(g.food.Get(i)) {
			ticks = l.b.env.Listener.Grilling(l.place(p, l.get(p)), c.Stack.WithCount(1), recipe, ticks)
			g, ok = e.Data.(*grill) // a listener may have written it anew
			if c.Stack = c.By.Held(c.Off); !ok || l.entity(p) != e || empty(c.Stack) || !empty(g.food.Get(i)) || !l.spend(c) {
				return refused
			}
			g.food.Set(i, c.Stack.WithCount(1))
			l.waves(c)
			l.wakeAt(p)
			g.done[i], g.needed[i] = 0, ticks
			l.b.env.Count.Once(c.By.Body(), "minecraft:interact_with_campfire")
			l.refresh(p)
			return done
		}
	}
	return refused
}

func runCampfire(l *level, p pos, s state, e *world.BlockEntity) {
	g, ok := e.Data.(*grill)
	if !ok {
		return
	}
	lit, changed := l.b.table.Is(s, block.Lit), false
	for i := range grillSlots {
		food := g.food.Get(i)
		if empty(food) || g.stopped[i] {
			continue
		}
		if !lit {
			if g.done[i] > 0 {
				g.done[i], changed = max(g.done[i]-coolsBy, 0), true
			}
			continue
		}
		changed = true
		if g.done[i]++; g.done[i] < g.needed[i] {
			continue
		}
		meal, _, recipe, ok := l.b.env.Goods.Roast(food)
		if !ok {
			meal, recipe = food, ""
		}
		if recipe != "" && !l.b.env.Listener.Cooking(l.place(p, s), food, &meal, recipe) {
			continue
		}
		if l.entity(p) != e || e.Data != entityData(g) {
			return
		}
		g.food.Take(i, food.Count)
		l.shed(p, meal)
		l.refresh(p)
	}
	if changed {
		l.changed(p)
	} else {
		l.waitForChange()
	}
}

func spillGrill(l *level, p pos, _ state, e blockEntity) {
	if g, ok := e.Data.(*grill); ok {
		for _, s := range g.food.Retire() {
			l.shed(p, s)
		}
	}
}

// --- beacons --------------------------------------------------------------------------------------------------------

const (
	beaconEvery   = 80 // ticks
	beaconLayers  = 4
	beaconReach   = 10 // blocks for each layer, and once more
	conduitEvery  = 40
	conduitHums   = 80
	conduitFrame  = 16 // blocks that wake a conduit
	conduitWhole  = 42 // blocks with which it fights
	conduitLasts  = 260
	conduitFights = 8 // blocks around it
)

const (
	savedReach     = "Paper.Range"
	farthestBeacon = 1024
)

// beacon is the data of a beacon. The effects are names, empty without one.
type beacon struct {
	levels             int32
	primary, secondary string
	reach              float64 // blocks, below 0 for what the pyramid gives
}

func newBeacon(*level, pos, state) entityData { return &beacon{reach: -1} }

func readBeacon(_ *Blocks, saved *nbt.Compound) entityData {
	d := &beacon{reach: -1}
	if own, ok := saved.Float64(savedReach); ok && own >= 0 {
		d.reach = min(own, farthestBeacon)
	}
	d.primary, _ = saved.String("primary_effect")
	d.secondary, _ = saved.String("secondary_effect")
	return d
}

func (d *beacon) Save(into *nbt.Compound) {
	if into.Put("Levels", d.levels).Delete(savedReach); d.reach >= 0 {
		into.Put(savedReach, d.reach)
	}
	for name, effect := range map[string]string{"primary_effect": d.primary, "secondary_effect": d.secondary} {
		if into.Delete(name); effect != "" {
			into.Put(name, effect)
		}
	}
}

func (d *beacon) ClientData() *nbt.Compound {
	all := nbt.NewCompound()
	d.Save(all)
	return all
}

func (l *level) beaconAt(p pos) *beacon {
	if e := l.entity(p); e != nil {
		d, _ := e.Data.(*beacon)
		return d
	}
	return nil
}

// Beacon returns the layers and the effects of a beacon, None for those it does not have.
func (b *Blocks) Beacon(at Place) (levels int32, primary, secondary registry.ID) {
	primary, secondary = registry.None, registry.None
	if d := b.of(at.Level).beaconAt(at.Pos); d != nil {
		effects := b.data.Reg["minecraft:mob_effect"]
		return d.levels, effects.ID(key.Key(d.primary)), effects.ID(key.Key(d.secondary))
	}
	return 0, primary, secondary
}

// TuneBeacon changes the effects of a beacon after a player chose them.
func (b *Blocks) TuneBeacon(at Place, primary, secondary registry.ID) {
	l := b.of(at.Level)
	d := l.beaconAt(at.Pos)
	if d == nil {
		return
	}
	effects := b.data.Reg["minecraft:mob_effect"]
	name := func(id registry.ID) string {
		if id == registry.None {
			return ""
		}
		return string(effects.Key(id))
	}
	d.primary, d.secondary = name(primary), name(secondary)
	l.sound(at.Pos, b.sounds.BeaconChosen, 1, 1, 0)
	l.refresh(at.Pos)
	l.shine(at.Pos, d)
}

func runBeacon(l *level, p pos, s state, e *world.BlockEntity) {
	l.waitForCheck(beaconEvery, 0)
	d, ok := e.Data.(*beacon)
	if !ok || l.world.Time%beaconEvery != 0 {
		return
	}
	was := d.levels
	if j := l.surveyed(p, s, checkBeacon); j != nil {
		d.levels = j.value
	} else if d.levels = 0; l.beamed(p) {
		d.levels = l.pyramid(p)
	}
	switch {
	case was == 0 && d.levels > 0:
		l.sound(p, l.b.sounds.BeaconOn, 1, 1, 0)
		l.b.env.Listener.Shining(l.place(p, s), true)
		l.feat(p, s, BeaconLit, "", int(d.levels), nil)
	case was > 0 && d.levels == 0:
		l.sound(p, l.b.sounds.BeaconOff, 1, 1, 0)
		l.b.env.Listener.Shining(l.place(p, s), false)
	case d.levels > 0:
		l.sound(p, l.b.sounds.BeaconHums, 1, 1, 0)
	}
	if now, ok := e.Data.(*beacon); ok && now.levels > 0 && l.entity(p) == e { // a listener may have given it other effects
		l.shine(p, now)
	}
}

func removedBeacon(l *level, p pos, s state, _ bool) {
	l.sound(p, l.b.sounds.BeaconOff, 1, 1, 0)
	l.b.env.Listener.Shining(l.place(p, s), false)
}

// pyramid counts the layers below a beacon.
func (l *level) pyramid(p pos) (layers int32) {
	for n := int32(1); n <= beaconLayers; n++ {
		for x := -n; x <= n; x++ {
			for z := -n; z <= n; z++ {
				if !l.b.table.In(l.get(block.Add(p, x, -n, z)), l.b.tags.BeaconBase) {
					return n - 1
				}
			}
		}
	}
	return beaconLayers
}

const opaque = 15

// beamed reports whether nothing stops the light of a beacon on its way to the sky.
func (l *level) beamed(p pos) bool {
	c := l.world.Column(p.Chunk())
	if c == nil {
		return false
	}
	for y := p.Y + 1; y < c.Height(world.WorldSurface, p.X, p.Z); y++ {
		s := c.Get(p.X, y, p.Z)
		if l.b.table.Info(s).Dampening >= opaque && !l.b.is(s, l.b.known.bedrock) {
			return false
		}
	}
	return true
}

func (l *level) shine(p pos, d *beacon) {
	if d.levels == 0 || d.primary == "" {
		return
	}
	r := float64(d.levels*beaconReach + beaconReach)
	if d.reach >= 0 {
		r = d.reach
	}
	strong, lasts := int32(0), (9+2*d.levels)*ticksPerSecond
	if d.levels >= beaconLayers && d.primary == d.secondary {
		strong = 1
	}
	l.visit(geom.AABB{
		Min: geom.Vec3{X: float64(p.X) - r, Y: float64(p.Y) - r, Z: float64(p.Z) - r},
		Max: geom.Vec3{X: float64(p.X) + 1 + r, Y: float64(l.Dim.MinY+l.Dim.Height()) + r, Z: float64(p.Z) + 1 + r},
	}, l.plays, func(e being) {
		l.bless(p, e, Blessing{key.Key(d.primary), strong, lasts, true})
		if d.levels >= beaconLayers && d.secondary != "" && d.secondary != d.primary && l.has(e) {
			l.bless(p, e, Blessing{key.Key(d.secondary), 0, lasts, false})
		}
	})
}

func (l *level) bless(p pos, e being, x Blessing) {
	if l.b.env.Listener.Blessing(l.place(p, l.get(p)), e, &x) && x.Effect != "" && l.has(e) {
		l.b.env.Beings.Afflict(e, x.Effect, x.Level, x.Ticks, true, "BEACON")
	}
}

// plays is true for the players that live and do not only watch.
func (l *level) plays(e being) bool {
	return e.Type == l.b.known.player && l.b.env.Beings.Describe(e).Living
}

// --- conduits -------------------------------------------------------------------------------------------------------

// conduit is the data of one.
type conduit struct {
	awake   bool
	loaded  bool        // it was saved, so nobody hears it wake
	frame   uint64      // the blocks around it at the last look
	murmurs int64       // when it can be heard again
	prey    entity.UUID // the monster it fights, zero for none
}

func newConduit(*level, pos, state) entityData { return &conduit{} }

func readConduit(_ *Blocks, saved *nbt.Compound) entityData {
	d := &conduit{loaded: true}
	prey, _ := saved.Get("Target")
	d.prey, _ = entity.ReadUUID(prey)
	return d
}

func (d *conduit) Save(into *nbt.Compound) {
	if into.Delete("Target"); d.prey != (entity.UUID{}) {
		into.Put("Target", d.prey.Ints())
	}
}

func (d *conduit) ClientData() *nbt.Compound {
	all := nbt.NewCompound()
	d.Save(all)
	return all
}

func runConduit(l *level, p pos, s state, e *world.BlockEntity) {
	d, ok := e.Data.(*conduit)
	if !ok {
		return
	}
	now := l.world.Time
	if d.awake {
		if now%conduitHums == 0 {
			l.sound(p, l.b.sounds.ConduitHums, 1, 1, 0)
		}
		if now > d.murmurs {
			d.murmurs = now + 60 + l.b.rand.Int64N(40)
			l.sound(p, l.b.sounds.ConduitMurmurs, 1, 1, 0)
		}
	}
	if (now+int64(p.X)+int64(p.Z))%conduitEvery != 0 {
		if !d.awake {
			l.waitForCheck(conduitEvery, int64(p.X)+int64(p.Z))
		}
		return
	}
	if j := l.surveyed(p, s, checkConduit); j != nil {
		d.frame = j.spots
	} else {
		d.frame = l.conduitFrame(p)
	}
	frame := int32(bits.OnesCount64(d.frame))
	if awake := frame >= conduitFrame; awake != d.awake {
		if d.awake, d.murmurs = awake, now; !d.loaded {
			l.sound(p, oneOf(awake, l.b.sounds.ConduitOn, l.b.sounds.ConduitOff), 1, 1, 0)
		}
	}
	d.loaded = false
	if frame >= conduitWhole {
		l.fight(p, d)
	} else if d.prey != (entity.UUID{}) {
		d.prey = entity.UUID{}
		l.refresh(p)
	}
	if !d.awake {
		l.waitForCheck(conduitEvery, int64(p.X)+int64(p.Z))
		return
	}
	r := float64(conduitReach(frame))
	middle := block.Middle(p)
	l.visit(geom.AABB{
		Min: geom.Vec3{X: middle.X - r, Y: middle.Y - r, Z: middle.Z - r}, Max: geom.Vec3{X: middle.X + r, Y: middle.Y + r, Z: middle.Z + r},
	}, l.plays, func(e being) {
		if e.Body.Pos.Minus(middle).Squared() < r*r && l.wet(e) {
			l.b.env.Beings.Afflict(e, "minecraft:conduit_power", 0, conduitLasts, true, "CONDUIT")
		}
	})
}

// conduitReach is how many blocks away a conduit helps with so many blocks around it.
func conduitReach(frame int32) int32 { return frame / 7 * 16 }

// conduitFrame returns which blocks of its frame a conduit has, none when water is missing on any side.
func (l *level) conduitFrame(p pos) (frame uint64) {
	for x := int32(-1); x <= 1; x++ {
		for y := int32(-1); y <= 1; y++ {
			for z := int32(-1); z <= 1; z++ {
				if l.b.table.Liquid(l.get(block.Add(p, x, y, z))) != block.Water {
					return 0
				}
			}
		}
	}
	framing(p, func(i int, at pos) {
		if l.b.table.In(l.get(at), l.b.tags.ConduitFrame) {
			frame |= 1 << i
		}
	})
	return frame
}

// framing calls f with the 42 places around a conduit where its frame can be.
func framing(p pos, f func(i int, at pos)) {
	i := 0
	for x := int32(-2); x <= 2; x++ {
		for y := int32(-2); y <= 2; y++ {
			for z := int32(-2); z <= 2; z++ {
				if x == 0 && max(y, -y, z, -z) == 2 || y == 0 && max(x, -x, z, -z) == 2 || z == 0 && max(x, -x, y, -y) == 2 {
					f(i, block.Add(p, x, y, z))
					i++
				}
			}
		}
	}
}

// about tells plugins what a conduit has found at its last look.
func (d *conduit) about(p pos) *nbt.Compound {
	frame := []int32{}
	framing(p, func(i int, at pos) {
		if d.frame>>i&1 != 0 {
			frame = append(frame, at.X, at.Y, at.Z)
		}
	})
	n := int32(len(frame) / 3)
	return nbt.NewCompound().Put("frame", frame).Put("range", conduitReach(n)).PutBool("active", d.awake).PutBool("hunting", n >= conduitWhole)
}

// fight hurts one monster near a whole conduit, always the same until it is dead or gone. Only then it looks for another one.
func (l *level) fight(p pos, d *conduit) {
	was := d.prey
	var prey being
	if was == (entity.UUID{}) {
		prey = l.monsterNear(p)
	} else if e := l.Ents.ByUUID(was); e != nil && !l.b.env.Beings.Describe(e).Dead && gap(block.At(e.Body.Pos), p) < conduitFights*conduitFights {
		prey = e
	}
	if d.prey = (entity.UUID{}); prey != nil {
		d.prey = prey.UUID
	}
	if d.prey != was {
		l.refresh(p)
	}
	if prey != nil {
		l.soundAt(prey.Body.Pos, l.b.sounds.ConduitHits, 1, 1, 0)
		l.b.env.Beings.Hurt(prey, "minecraft:magic", 4, nil, nil)
	}
}

// monsterNear chooses one of the monsters that are wet.
func (l *level) monsterNear(p pos) (chosen being) {
	n := 0
	area := geom.AABB{Min: geom.Vec3{X: -conduitFights, Y: -conduitFights, Z: -conduitFights}, Max: geom.Vec3{X: conduitFights + 1, Y: conduitFights + 1, Z: conduitFights + 1}}
	l.Ents.InBox(block.Placed(area, p), func(e being) bool {
		if l.b.known.monsters[e.Type] && l.wet(e) {
			if about := l.b.env.Beings.Describe(e); about.Living && !about.Dead {
				if n++; l.b.rand.IntN(n) == 0 {
					chosen = e
				}
			}
		}
		return true
	})
	return chosen
}

// wet tells whether a being is in water or in the rain.
func (l *level) wet(e being) bool {
	return l.space.Immerse(&e.Body, e.Body.Size.Height).Water > 0 || l.rainsOn(block.At(e.Body.Pos))
}
