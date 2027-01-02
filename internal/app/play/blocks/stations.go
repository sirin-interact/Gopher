package blocks

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// opening makes the use function of blocks that show a window without content of their own.
func opening(kind WindowKind) func(*level, pos, state, *Click) result {
	return func(l *level, p pos, s state, c *Click) result {
		w := Window{Kind: kind}
		if kind == Beacon {
			w.Entities[0] = l.entity(p) // which may have a lock and a name
		}
		c.By.Open(l.place(p, s), w)
		return done
	}
}

// Measured: a cat that sits on an ender chest does not keep it shut.
func useEnderChest(l *level, p pos, s state, c *Click) result {
	if !l.b.table.Any(l.get(block.Next(p, geom.Up)), registry.Conducts) {
		c.By.Open(l.place(p, s), Window{Kind: EnderChest})
	}
	return done
}

// openShulker opens the box when its lid has room.
func openShulker(l *level, p pos, s state, c *Click) result {
	if l.lidStuck(p, l.b.table.Facing(s)) {
		return done
	}
	return openStorage(l, p, s, c)
}

// lidStuck reports whether a block, a boat or a shulker is in the half of a block that the lid of a shulker box needs.
func (l *level) lidStuck(p pos, way face) bool {
	at := block.Next(p, way)
	room := lidRoom(at, way)
	for _, there := range [2]pos{at, block.Next(at, geom.Down)} { // the lower one may be a fence, which is higher than a block
		if slices.ContainsFunc(l.b.table.Walls(l.get(there)), func(w geom.AABB) bool { return entity.Overlap(block.Placed(w, there), room) }) {
			return true
		}
	}
	stuck := false
	l.within(room, func(e being) bool {
		kind := &l.b.data.Entities[e.Type]
		stuck = kind.Is("AbstractBoat") || kind.Is("Shulker") && !l.b.env.Beings.Describe(e).Dead
		return !stuck
	})
	return stuck
}

// gape lets go of all that an opening shulker box held, and of what hangs or lies in the way of its lid.
func (l *level) gape(p pos, s state) {
	l.around(p, l.kind(s).id, noFace)
	l.reshapeAround(p, s, 0, deepest-1)
	way := l.b.table.Facing(s)
	l.visit(lidRoom(block.Next(p, way), way), func(being) bool { return true }, func(e being) { l.b.env.Beings.Dislodge(e) })
}

// lidRoom is the half of the block at a place that a lid opening that way needs.
func lidRoom(at pos, way face) geom.AABB { return lidPart(at, way, 0, lidHeight) }

// keepContent leaves everything in a shulker box, because the item that drops carries it.
func keepContent(*level, pos, state, blockEntity) {}

// --- cauldrons ------------------------------------------------------------------------------------------------------

func cauldronMeasure(l *level, _ pos, s state) int {
	if l.b.is(s, l.b.known.lavaCauldron) {
		return 3
	}
	return l.b.table.Get(s, block.Level)
}

// poured are the statistics of a cauldron.
var poured = map[Pour]key.Key{
	BucketFill: "minecraft:use_cauldron", BucketEmpty: "minecraft:fill_cauldron", BottleFill: "minecraft:use_cauldron", BottleEmpty: "minecraft:use_cauldron",
	BannerWash: "minecraft:clean_banner", ArmorWash: "minecraft:clean_armor", ShulkerWash: "minecraft:clean_shulker_box",
}

func useCauldronWith(l *level, p pos, s state, c *Click) result {
	k, t := &l.b.known, l.b.table
	id := c.Stack.Item
	empty, water, lava, snow := l.b.is(s, k.cauldron), l.b.is(s, k.waterCauldron), l.b.is(s, k.lavaCauldron), l.b.is(s, k.snowyPot)
	full := t.Get(s, block.Level) == 3
	swap := func(to item.Stack, next state, sound registry.ID, why Pour) result {
		if take := why == BucketFill; (take || why == BucketEmpty) && (!l.b.env.Listener.Filling(c.By, l.place(p, s), p, c.Side, take, c.Off, &to) || l.get(p) != s) {
			return refused
		}
		if !l.stir(p, s, next, why, c.By.Body(), func() bool { return l.swapFor(c, to) }) {
			return refused
		}
		l.b.env.Count.Once(c.By.Body(), poured[why])
		l.sound(p, sound, 1, 1, 0)
		return done
	}
	x := &l.b.sounds
	switch {
	case id == k.waterBucket:
		return swap(one(k.bucket), t.With(k.waterCauldron, block.Level, 3), x.BucketEmpty, BucketEmpty)
	case id == k.lavaBucket:
		return swap(one(k.bucket), k.lavaCauldron, x.BucketEmptyLava, BucketEmpty)
	case id == k.snowBucket:
		return swap(one(k.bucket), t.With(k.snowyPot, block.Level, 3), x.BucketEmptySnow, BucketEmpty)
	case id == k.bucket && lava:
		return swap(one(k.lavaBucket), k.cauldron, x.BucketFillLava, BucketFill)
	case id == k.bucket && water && full:
		return swap(one(k.waterBucket), k.cauldron, x.BucketFill, BucketFill)
	case id == k.bucket && snow && full:
		return swap(one(k.snowBucket), k.cauldron, x.BucketFillSnow, BucketFill)
	case id == k.bottle && water:
		return swap(l.b.env.Items.Bottled(), l.lowered(s), x.BottleFill, BottleFill)
	case c.Stack.Item == k.potion && l.b.env.Items.IsWater(c.Stack) && (empty || water && !full):
		next := k.waterCauldron
		if water {
			next = t.With(s, block.Level, t.Get(s, block.Level)+1)
		} else {
			next = t.With(next, block.Level, 1)
		}
		return swap(one(k.bottle), next, x.BottleEmpty, BottleEmpty)
	case water:
		if washed, ok := l.b.env.Items.Washed(c.Stack); ok {
			why, name := ArmorWash, l.b.data.Items[id].Key
			switch {
			case strings.HasSuffix(string(name), "_banner"):
				why = BannerWash
			case strings.HasSuffix(string(name), "shulker_box"):
				why = ShulkerWash
			}
			take := func() bool {
				if c.By.Gone() || !item.Equal(c.By.Held(c.Off), c.Stack) { // or what a listener took away would be there twice
					return false
				}
				switch {
				case why == ArmorWash: // the whole stack, in creative mode as well
					c.By.SetHeld(c.Off, washed)
				case c.By.Creative():
					c.By.Give(washed)
				default:
					return l.swapFor(c, washed)
				}
				return true
			}
			if !l.stir(p, s, l.lowered(s), why, c.By.Body(), take) {
				return refused
			}
			l.b.env.Count.Once(c.By.Body(), poured[why])
			return ByBlock
		}
	}
	return passed
}

// lowered returns a cauldron with one level less.
func (l *level) lowered(s state) state {
	if n := l.b.table.Get(s, block.Level); n > 1 {
		return l.b.table.With(s, block.Level, n-1)
	}
	return l.b.known.cauldron
}

func insideCauldron(l *level, p pos, s state, e being) {
	hot := l.b.is(s, l.b.known.lavaCauldron)
	surface := 6 + 3*l.b.table.Get(s, block.Level)
	if hot {
		surface = 15
	}
	if e.Body.Pos.Y > float64(p.Y)+float64(surface)/16 {
		return
	}
	if hot {
		l.b.env.Beings.Scald(e, p)
		return
	}
	if l.b.env.Beings.Douse(e) {
		next := l.lowered(s)
		if l.b.is(s, l.b.known.snowyPot) && l.b.is(next, l.b.known.snowyPot) { // what is left of the snow melts
			next = l.b.table.With(l.b.known.waterCauldron, block.Level, l.b.table.Get(next, block.Level))
		}
		l.stir(p, s, next, Extinguish, e, nil)
	}
}

// heardPours are the noises of a cauldron. All other changes of one are heard as those of a block.
var heardPours = map[Pour]noise.Event{BucketEmpty: noise.FluidPlace, BottleEmpty: noise.FluidPlace, BucketFill: noise.FluidPickup, BottleFill: noise.FluidPickup}

// stir changes a cauldron unless somebody objects.
func (l *level) stir(p pos, s, next state, why Pour, by being, costs price) bool {
	if !l.b.env.Listener.Pouring(l.place(p, s), &next, why, by) || l.get(p) != s || !costs.paid() {
		return false
	}
	defer l.b.hush()()
	if l.get(p) == s { // others have heard of what the hands had no room for
		l.set(p, next, notify)
	}
	what, pours := heardPours[why]
	if pours {
		l.noiseAt(what, p, nil, 0) // put down to nobody
	}
	if !pours || why == BottleFill { // which is heard as both
		l.noiseAt(noise.BlockChange, p, nil, next)
	}
	return true
}

// --- candles, campfires and cake ------------------------------------------------------------------------------------

func useCandle(l *level, p pos, s state, c *Click) result {
	if !l.b.table.Is(s, block.Lit) || !empty(c.Stack) {
		return passed
	}
	l.set(p, l.doused(p, s), notify)
	return done
}

// doused returns a state without its flame, and lets everybody hear it go out.
func (l *level) doused(p pos, s state) state {
	k := l.kind(s)
	if !k.is(burnable) || !l.b.table.Is(s, block.Lit) {
		return s
	}
	sound := l.b.sounds.CandleExtinguish
	if k.is(campfire) {
		sound = l.b.sounds.FireExtinguish
	}
	l.sound(p, sound, 1, 1, 0)
	return l.b.table.Put(s, block.Lit, false)
}

// flooded returns the state of a block that water comes into, and lets everybody hear it.
func (l *level) flooded(p pos, s state) state {
	if l.b.table.Has(s, block.Hydration) {
		l.sound(p, l.b.sounds.GhastSoaks, 1, 1, 0)
	}
	return l.b.table.Put(l.doused(p, s), block.Waterlogged, true)
}

// struckCandle lights candles and campfires. Shots of mobs light candles whatever the rule about them says.
func struckCandle(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	beings := l.b.env.Beings
	if by == nil || !beings.Describe(by).Burning || l.b.table.Is(s, block.Lit) || l.b.table.Is(s, block.Waterlogged) || l.kind(s).is(campfire) && !beings.ShotMayGrief(by) {
		return
	}
	why := ByArrow // also of bobbers and all else that burns, for which plugins have no word
	if l.b.data.Entities[by.Type].Is("Fireball") {
		why = ByFireball
	}
	if l.b.env.Listener.Igniting(l.place(p, s), why, by, p) && l.get(p) == s {
		l.set(p, l.b.table.Put(s, block.Lit, true), notify)
	}
}

func cakeMeasure(l *level, _ pos, s state) int { return 14 - 2*l.b.table.Get(s, block.Bites) }

const (
	eatsCake       = "minecraft:eat_cake_slice"
	cakeFood       = 2 // of each slice
	cakeSaturation = 0.4
)

func useCake(l *level, p pos, s state, c *Click) result {
	if !c.By.Feed(cakeFood, cakeSaturation) {
		return passed
	}
	l.b.env.Count.Once(c.By.Body(), eatsCake)
	t, next := l.b.table, l.remains(s)
	if n := t.Get(s, block.Bites); n < 6 {
		next = t.With(s, block.Bites, n+1)
	}
	l.swap(p, s, next, notify)
	return done
}

func useCakeWith(l *level, p pos, s state, c *Click) result {
	if l.b.table.Get(s, block.Bites) != 0 {
		return passed
	}
	topped := l.b.candleCakes[l.b.blockOf(c.Stack)]
	if topped == block.Air {
		return passed
	}
	if !l.b.env.Listener.Touching(c.By.Body(), l.place(p, s), topped) || l.get(p) != s {
		return refused
	}
	if !l.spend(c) {
		return passed
	}
	l.sound(p, l.b.sounds.CakeCandle, 1, 1, 0)
	l.set(p, topped, notify)
	return done
}

func useCandleCake(l *level, p pos, s state, c *Click) result {
	if c.Side == geom.Up || c.Cursor.Y > 0.5 {
		if r := useCandle(l, p, s, c); r != passed {
			return r
		}
	}
	cake := l.b.known.cake
	if cake == block.Air || !c.By.Feed(cakeFood, cakeSaturation) {
		return passed
	}
	l.b.env.Count.Once(c.By.Body(), eatsCake)
	if l.get(p) == s {
		l.spoil(&Broken{Pos: p, State: s, By: c.By.Body()}, l.b.table.With(cake, block.Bites, 1), notify)
	}
	return done
}

// --- composter ------------------------------------------------------------------------------------------------------

const (
	compostFull  = 7
	compostReady = 8
)

func composterMeasure(l *level, _ pos, s state) int { return l.b.table.Get(s, block.Level) }

func useComposterWith(l *level, p pos, s state, c *Click) result {
	if l.b.table.Get(s, block.Level) >= compostReady {
		return passed
	}
	if _, ok := l.b.env.Items.Compost(c.Stack); !ok {
		return passed
	}
	if l.b.table.Get(s, block.Level) < compostFull {
		if !l.compost(p, s, c.Stack, c.By.Body(), func() bool { return l.spend(c) }) {
			return refused
		}
	}
	return done
}

// compost puts one item into a composter.
func (l *level) compost(p pos, s state, waste item.Stack, by being, costs price) bool {
	layers, ok := l.rots(p, s, waste, by)
	if !ok || l.get(p) != s {
		return false
	}
	if now := l.heaped(s, layers); by != nil && now != s && (!l.b.env.Listener.Touching(by, l.place(p, s), now) || l.get(p) != s) || !costs.paid() {
		return false
	}
	l.heap(p, s, layers)
	return true
}

// rots returns by how many layers an item raises a composter. The first layer always succeeds. ok is false when the item does not go in.
func (l *level) rots(p pos, s state, waste item.Stack, by being) (layers int32, ok bool) {
	compost, ok := l.b.env.Items.Compost(waste)
	n := l.b.table.Get(s, block.Level)
	if !ok || n >= compostFull {
		return 0, false
	}
	layers, exact := l.b.env.Items.Layers(l.place(p, s), l.b.env.Sky, by, waste)
	if !exact && (n == 0 && compost.Chance > 0 || l.b.rand.Float64() < float64(compost.Chance)) {
		layers = max(int32(compost.Layers), 1)
	}
	ok = l.b.env.Listener.Composting(l.place(p, s), waste, by, &layers)
	return max(layers, 0), ok
}

// heaped returns a composter with more layers in it.
func (l *level) heaped(s state, layers int32) state {
	return l.b.table.With(s, block.Level, min(l.b.table.Get(s, block.Level)+int(layers), compostFull))
}

// heap raises a composter and shows it, also when nothing has become of what went in.
func (l *level) heap(p pos, s state, layers int32) {
	up := int32(0)
	if layers > 0 {
		up = 1
		s = l.heaped(s, layers)
		l.set(p, s, notify)
		if l.b.table.Get(s, block.Level) == compostFull {
			l.schedule(p, s, 20)
		}
	}
	l.happen(p, "COMPOSTER_FILL", up, 0)
}

func tickComposter(l *level, p pos, s state) {
	if l.b.table.Get(s, block.Level) == compostFull {
		l.set(p, l.b.table.With(s, block.Level, compostReady), notify)
		l.sound(p, l.b.sounds.ComposterReady, 1, 1, 0)
	}
}

func placedComposter(l *level, p pos, s, _ state, _ bool) {
	if l.b.table.Get(s, block.Level) == compostFull {
		l.schedule(p, s, 20)
	}
}

func useComposter(l *level, p pos, s state, _ *Click) result {
	if l.b.table.Get(s, block.Level) != compostReady {
		return passed
	}
	l.set(p, l.b.table.With(s, block.Level, 0), notify)
	l.toss(block.Next(p, geom.Up), one(l.b.known.boneMeal))
	l.sound(p, l.b.sounds.ComposterEmpty, 1, 1, 0)
	return done
}

// --- beds, anchors and portals --------------------------------------------------------------------------------------

// useBed sends the player to sleep at the head of the bed, or destroys both where nobody can sleep.
func useBed(l *level, p pos, s state, c *Click) result {
	other := block.Next(p, l.otherHalf(s))
	if !l.completes(s, l.get(other)) {
		return refused
	}
	head := p
	if l.b.table.Get(s, block.Part) == block.Foot {
		head = other
	}
	l.waves(c)
	if !l.bedRule(s, head).bursts {
		c.By.Sleep(head)
		return done
	}
	if l.b.env.Listener.Bursting(c.By, l.place(head, l.get(head)), true) && l.get(p) == s && l.completes(s, l.get(other)) {
		l.burst(head) // the foot falls apart by itself
	}
	return done
}

// useStrawBed is only for sleeping. Where nobody can, the bed falls apart without a bang.
func useStrawBed(l *level, p pos, s state, c *Click) result {
	other := block.Next(p, l.otherHalf(s))
	head, foot := p, other
	if l.b.table.Get(s, block.Part) == block.Foot {
		head, foot = other, p
	}
	if !l.completes(s, l.get(other)) || !l.bedRule(s, head).bursts {
		return useBed(l, p, s, c)
	}
	l.waves(c)
	if l.b.env.Listener.Bursting(c.By, l.place(head, l.get(head)), false) && l.get(p) == s && l.completes(s, l.get(other)) {
		pieces := l.get(foot)
		l.remove(other, rigid)
		l.remove(p, notify)
		l.happen(foot, "PARTICLES_DESTROY_BLOCK", int32(pieces), 0)
		l.sound(p, l.b.soundNamed("minecraft:block.straw_bed.break_leave"), 1, 1, 0)
	}
	return done
}

// burst lets a block explode that a player cannot use in this dimension. Nobody is to blame for that.
func (l *level) burst(p pos) {
	s := l.get(p)
	l.remove(p, notify)
	l.explode(&explosion{at: block.Middle(p), power: 5, fire: true, block: s, decay: l.flag("minecraft:block_explosion_drop_decay")})
}

// Occupy marks both halves of a bed as used or free.
func (b *Blocks) Occupy(at Place, taken bool) {
	l := b.of(at.Level)
	if s := l.get(at.Pos); l.kind(s).is(bed) {
		l.set(at.Pos, b.table.Put(s, block.Occupied, taken), notify)
	}
}

func anchorMeasure(l *level, _ pos, s state) int { return l.b.table.Get(s, block.Charges) * 15 / 4 }

func useAnchorWith(l *level, p pos, s state, c *Click) result {
	n := l.b.table.Get(s, block.Charges)
	if c.Stack.Item != l.b.known.glowstone || n >= 4 || !l.spend(c) {
		return passed
	}
	l.set(p, l.b.table.With(s, block.Charges, n+1), notify)
	l.sound(p, l.b.sounds.AnchorCharge, 1, 1, 0)
	return done
}

func useAnchor(l *level, p pos, s state, c *Click) result {
	if l.b.table.Get(s, block.Charges) == 0 {
		return passed
	}
	if !l.grants(l.b.says.anchors, p) {
		l.waves(c)
		l.burst(p)
		return done
	}
	if c.By.SetHome(l.Level, p) {
		l.waves(c)
		l.sound(p, l.b.sounds.AnchorSet, 1, 1, 0)
	}
	return done
}

func frameMeasure(l *level, _ pos, s state) int { return fullPower * l.b.table.Get(s, block.Eye) }

// fillFrame puts an eye into the frame of an end portal, and opens the portal when it was the last one.
func (l *level) fillFrame(at pos, c *Click) result {
	t := l.b.table
	s := l.get(at)
	if !l.kind(s).is(portalFrameBlock) || t.Is(s, block.Eye) {
		return passed
	}
	filled := t.Put(s, block.Eye, true)
	if !l.b.env.Listener.Touching(c.By.Body(), l.place(at, s), filled) || l.get(at) != s || !l.shows(at, filled, c, at) {
		return refused
	}
	if !l.spend(c) {
		return passed
	}
	l.set(at, filled, 0)
	l.measured(at, t.Block(s))
	l.happen(at, "END_PORTAL_FRAME_FILL", 0, 0)
	if corner, ok := l.endRing(at); ok {
		for x := range int32(3) {
			for z := range int32(3) {
				l.set(block.Add(corner, x, 0, z), l.b.known.endPortal, 0)
			}
		}
		if at := block.Add(corner, 1, 0, 1); l.b.env.Loud == nil || !l.b.env.Loud(l.Level, "SOUND_END_PORTAL_SPAWN", at) {
			l.b.env.Audience.Nearby(l.Level, block.Middle(at), l.settings.PortalHeard, 0, &out.WorldEvent{Code: l.b.data.LevelEvents["SOUND_END_PORTAL_SPAWN"], Pos: at})
		}
	}
	return done
}

// endRing looks for a whole ring of twelve frames with eyes around p. It returns the corner of its inside.
func (l *level) endRing(p pos) (pos, bool) {
	t := l.b.table
	for x := int32(-3); x <= 3; x++ {
		for z := int32(-3); z <= 3; z++ {
			corner := block.Add(p, x, 0, z)
			whole := true
			for _, side := range block.Sides {
				for i := int32(-1); i <= 1 && whole; i++ {
					at := block.Add(corner, 1, 0, 1)
					at = block.Far(block.Far(at, side, 2), block.Right(side), i)
					s := l.get(at)
					whole = l.kind(s).is(portalFrameBlock) && t.Is(s, block.Eye) && t.Facing(s) == block.Opposite(side)
				}
			}
			if whole {
				return corner, true
			}
		}
	}
	return pos{}, false
}

// --- small things ---------------------------------------------------------------------------------------------------

func lightOre(l *level, p pos, s state, by being) {
	lit := l.b.table.Put(s, block.Lit, true)
	if lit != s && l.mayBecome(p, s, lit, by) {
		l.set(p, lit, notify)
	}
}

// mayBecome asks whether somebody may change a block. Who has gone meanwhile is not asked about.
func (l *level) mayBecome(p pos, s, to state, by being) bool {
	return (by == nil || !l.has(by) || l.b.env.Listener.Touching(by, l.place(p, s), to)) && l.get(p) == s
}

func attackOre(l *level, p pos, s state, by Player) { lightOre(l, p, s, by.Body()) }

func steppedOre(l *level, p pos, s state, e being) {
	if !l.b.env.Beings.Describe(e).Sneaking && l.b.env.Listener.Triggering(e, l.place(p, s)) && l.get(p) == s {
		lightOre(l, p, s, e)
	}
}

func useOre(l *level, p pos, s state, c *Click) result {
	lightOre(l, p, s, c.By.Body())
	return passed
}

func randomOre(l *level, p pos, s state) { l.turn(p, s, l.b.table.Put(s, block.Lit, false), Fades, p) }

func idleUnlit(l *level, _ pos, s state) bool { return !l.b.table.Is(s, block.Lit) }

// teleportEgg moves a dragon egg to a free place near, from 26.1 on only to one with something below it.
func (l *level) teleportEgg(p pos, s state) {
	r, floats := l.b.rand, l.b.data.ID("minecraft:item", "minecraft:golden_dandelion") == registry.None
	for range 1000 {
		x, y, z := r.Int32N(16)-r.Int32N(16), r.Int32N(8)-r.Int32N(8), r.Int32N(16)-r.Int32N(16)
		to := block.Add(p, x, y, z)
		if !l.air(to) || !l.loaded(to) || !l.inside(to) || !floats && l.air(block.Next(to, geom.Down)) {
			continue
		}
		if l.b.env.Listener.Flowing(l.place(p, s), to, geom.Down) && l.get(p) == s {
			l.happen(p, "PARTICLES_DRAGON_EGG_TELEPORT", (x+16)<<16|(y+8)<<8|(z+16), 0)
			l.set(to, s, 0)
			l.remove(p, 0)
		}
		return
	}
}

func useEgg(l *level, p pos, s state, _ *Click) result {
	l.teleportEgg(p, s)
	return done
}

func attackEgg(l *level, p pos, s state, _ Player) { l.teleportEgg(p, s) }

func usePotWith(l *level, p pos, s state, c *Click) result {
	planted := l.b.potted[l.b.blockOf(c.Stack)]
	switch {
	case planted == block.Air:
		return passed
	case l.kind(s).into != block.Air:
		return refused
	}
	if !l.b.env.Listener.Potting(c.By, l.place(p, s), c.Stack, true) || l.get(p) != s || !l.spend(c) {
		return refused
	}
	l.set(p, planted, notify)
	l.b.env.Count.Once(c.By.Body(), "minecraft:pot_flower")
	return done
}

func usePot(l *level, p pos, s state, c *Click) result {
	plant := l.kind(s).into
	if plant == block.Air {
		return passed
	}
	flower := one(l.b.data.Blocks[l.b.table.Block(plant)].Item)
	if !l.b.env.Listener.Potting(c.By, l.place(p, s), flower, false) || l.get(p) != s {
		return refused
	}
	if l.set(p, l.b.emptyPot, notify); c.By.Gone() {
		l.toss(p, flower)
	} else {
		c.By.Give(flower)
	}
	return done
}

func usePumpkinWith(l *level, p pos, s state, c *Click) result {
	if c.Stack.Item != l.b.known.shears || l.b.known.carved == block.Air {
		return passed
	}
	drops := l.rolled(p, "minecraft:carve/pumpkin", c.Stack, s)
	if !l.b.env.Listener.Shearing(c.By, l.place(p, s), c.Stack, c.Off, &drops) || l.get(p) != s {
		return refused
	}
	side := c.Side
	if !block.Horizontal(side) {
		side = block.Opposite(block.Looking(c.By.Body().Body.Rot.Yaw))
	}
	l.sound(p, l.b.sounds.PumpkinCarve, 1, 1, 0)
	l.set(p, l.b.table.Turn(l.b.known.carved, side), notify)
	r, way := l.b.rand, block.Toward(side)
	for _, seeds := range drops {
		if !empty(seeds) && l.flag("minecraft:block_drops") {
			at := geom.Vec3{X: float64(p.X) + 0.5 + way.X*0.65, Y: float64(p.Y) + 0.1, Z: float64(p.Z) + 0.5 + way.Z*0.65}
			l.b.env.Beings.Serve(l.Level, at, geom.Vec3{X: way.X*0.05 + r.Float64()*0.02, Y: 0.05, Z: way.Z*0.05 + r.Float64()*0.02}, seeds)
		}
	}
	l.b.returnDrops(drops)
	l.wearOut(c, 1)
	return done
}

func hiveMeasure(l *level, _ pos, s state) int { return l.b.table.Get(s, block.Honey) }

const hiveFull = 5

func useHiveWith(l *level, p pos, s state, c *Click) result {
	k := &l.b.known
	if l.b.table.Get(s, block.Honey) < hiveFull {
		return passed
	}
	empty := l.b.table.With(s, block.Honey, 0)
	defer l.b.hush()()
	switch c.Stack.Item {
	case k.shears:
		drops := l.rolled(p, "minecraft:harvest/beehive", c.Stack, s)
		if !l.b.env.Listener.Shearing(c.By, l.place(p, s), c.Stack, c.Off, &drops) || l.get(p) != s {
			return refused
		}
		l.soundAt(c.By.Body().Body.Pos, l.b.sounds.HiveShear, 1, 1, 0)
		l.set(p, empty, notify)
		l.scatter(p, drops)
		l.wearOut(c, 1)
		l.noiseAt(noise.Shear, p, c.By.Body(), 0)
	case k.bottle:
		if !l.swapFor(c, one(k.honeyBottle)) {
			return refused
		}
		l.soundAt(c.By.Body().Body.Pos, l.b.sounds.BottleFill, 1, 1, c.By.Body().ID)
		if !l.swap(p, s, empty, notify) { // others have heard of a bottle that found no room
			return done
		}
		l.noiseAt(noise.FluidPickup, p, c.By.Body(), 0)
	default:
		return passed
	}
	if e := l.entity(p); len(beesIn(e)) > 0 && !l.smoky(p) {
		l.emptyHive(p, s, e, c.By.Body())
		l.b.env.Beings.AngerBees(l.Level, p)
	}
	return done
}

// combs shears a full hive. It is false for everything else.
func (l *level) combs(p pos, tool item.Stack) bool {
	s := l.get(p)
	if !l.kind(s).is(hive) || l.b.table.Get(s, block.Honey) < hiveFull {
		return false
	}
	l.sound(p, l.b.sounds.HiveShear, 1, 1, 0)
	drops := l.rolled(p, "minecraft:harvest/beehive", tool, s)
	l.tapHive(p, s)
	l.scatter(p, drops)
	l.noiseAt(noise.Shear, p, nil, 0)
	return true
}

func feedRooted(l *level, p pos, _ state, by Player) bool {
	down := block.Next(p, geom.Down)
	roots, ok := l.b.table.Find("minecraft:hanging_roots")
	return ok && l.air(down) && l.reachable(down) && l.fertilized(p, l.get(p), by, Change{down, roots})
}

// rolled returns what a loot table gives for a block that stays.
func (l *level) rolled(p pos, table key.Key, tool item.Stack, s state) []item.Stack {
	if l.b.env.Spoils == nil {
		return nil
	}
	return l.b.env.Spoils.Roll(l.Level, l.b.takeDrops(), table, &Broken{Pos: p, State: s, Tool: tool})
}

func dugInfested(l *level, p pos, s state, broken *Broken, by Player) {
	if by == nil || !by.Creative() {
		l.releaseSilverfish(p, broken)
	}
}

// gentle reports whether an enchantment of a tool has a tag that keeps something from happening to a block, as silk touch does.
func (b *Blocks) gentle(tool item.Stack, tag key.Key) bool {
	return b.env.Spoils != nil && b.env.Spoils.Enchanted(tool, tag)
}

func (l *level) releaseSilverfish(p pos, broken *Broken) {
	if !l.flag("minecraft:block_drops") || l.b.gentle(broken.Tool, "minecraft:prevents_infested_spawns") {
		return
	}
	l.b.env.Beings.Hatch(l.Level, "minecraft:silverfish", p.Foot(), "SILVERFISH_BLOCK")
}

func blownInfested(l *level, p pos, _ state, broken *Broken) { l.releaseSilverfish(p, broken) }

func tiltDripleaf(l *level, p pos, s state, to int, sound registry.ID, delay int32) {
	t := l.b.table
	s = t.With(s, block.Tilt, to)
	l.set(p, s, notify)
	if sound != registry.None {
		l.sound(p, sound, 1, l.b.rand.Float32()*0.4+0.8, 0)
	}
	if delay > 0 {
		l.schedule(p, s, delay)
	}
}

func struckDripleaf(l *level, p pos, s state, e being, _ face, _ geom.Vec3) {
	if l.mayTilt(p, s, block.TiltFull, e) {
		tiltDripleaf(l, p, s, block.TiltFull, l.b.sounds.DripleafDown, 100)
	}
}

func (l *level) mayTilt(p pos, s state, to int, e being) bool {
	return l.mayBecome(p, s, l.b.table.With(s, block.Tilt, to), e)
}

func struckAmethyst(l *level, p pos, _ state, _ being, _ face, _ geom.Vec3) {
	for _, sound := range [...]registry.ID{l.b.sounds.AmethystHit, l.b.sounds.AmethystChime} {
		l.sound(p, sound, 1, 0.5+l.b.rand.Float32()*1.2, 0)
	}
}

func insideDripleaf(l *level, p pos, s state, e being) {
	t := l.b.table
	if t.Get(s, block.Tilt) != block.TiltNone || l.powered(p) || !e.Body.OnGround || e.Body.Pos.Y <= float64(p.Y)+11./16 {
		return
	}
	if l.mayTread(p, s, e) && l.get(p) == s && l.mayTilt(p, s, block.TiltUnstable, e) {
		tiltDripleaf(l, p, s, block.TiltUnstable, registry.None, 10)
	}
}

func tickDripleaf(l *level, p pos, s state) {
	t, x := l.b.table, &l.b.sounds
	if l.powered(p) {
		if t.Get(s, block.Tilt) != block.TiltNone {
			tiltDripleaf(l, p, s, block.TiltNone, x.DripleafUp, 0)
		}
		return
	}
	switch t.Get(s, block.Tilt) {
	case block.TiltUnstable:
		tiltDripleaf(l, p, s, block.TiltPartial, x.DripleafDown, 10)
	case block.TiltPartial:
		tiltDripleaf(l, p, s, block.TiltFull, x.DripleafDown, 100)
	case block.TiltFull:
		tiltDripleaf(l, p, s, block.TiltNone, x.DripleafUp, 0)
	}
}

func updateDripleaf(l *level, p pos, s state, _ registry.ID, _ bool) {
	if l.b.table.Get(s, block.Tilt) != block.TiltNone && l.powered(p) {
		tiltDripleaf(l, p, s, block.TiltNone, l.b.sounds.DripleafUp, 0)
	}
}

func insidePlate(l *level, p pos, s state, e being) {
	if plateStrength(l, p, s) == 0 && !l.refused(p, e) {
		l.weigh(p, s)
	}
}

func insideLily(l *level, p pos, s state, e being) {
	if l.b.boats[e.Type] {
		l.destroy(p, true)
	}
}

func insideButton(l *level, p pos, s state, _ being) {
	if l.kind(s).wood.byArrow && !l.b.table.Is(s, block.Powered) && l.arrowIn(p, s) {
		l.press(p, s)
	}
}

// EnchantingPower counts the bookshelves that an enchanting table can use: two blocks away with nothing in between.
func (b *Blocks) EnchantingPower(l *tick.Level, table geom.BlockPos) (n int32) {
	lvl := b.of(l)
	for x := int32(-2); x <= 2; x++ {
		for z := int32(-2); z <= 2; z++ {
			if max(x, -x, z, -z) != 2 {
				continue
			}
			for y := range int32(2) {
				if b.table.In(lvl.get(block.Add(table, x, y, z)), b.tags.PowerProviders) && b.table.In(lvl.get(block.Add(table, x/2, y, z/2)), b.tags.PowerTransmitters) {
					n++
				}
			}
		}
	}
	return n
}

// AnvilUsed wears an anvil out after somebody took something from it. ask may forbid that or change what the anvil becomes, air when it breaks.
func (b *Blocks) AnvilUsed(l *tick.Level, at geom.BlockPos, ask func(now registry.State, to *registry.State) bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	k := lvl.kind(s)
	if !k.is(anvil) {
		return
	}
	to := s
	if lvl.chance(0.12) {
		if to = block.Air; k.second != block.Air {
			to = b.table.Copy(s, k.second)
		}
		if ask != nil && !ask(s, &to) {
			to = s
		}
		if lvl.get(at) != s {
			return
		}
	}
	if to == block.Air {
		lvl.remove(at, 0)
		lvl.happen(at, "SOUND_ANVIL_BROKEN", 0, 0)
		return
	}
	if to != s {
		lvl.set(at, to, 0)
	}
	lvl.happen(at, "SOUND_ANVIL_USED", 0, 0)
}

// Took lets everybody hear that somebody has taken what a station made, unless that was already so at the time last. It returns the time.
func (b *Blocks) Took(l *tick.Level, at geom.BlockPos, sound key.Key, last int64) int64 {
	lvl := b.of(l)
	if lvl.world.Time != last {
		lvl.sound(at, b.soundNamed(string(sound)), 1, 1, 0)
	}
	return lvl.world.Time
}

// Worked is Took for stations with an effect of their own.
func (b *Blocks) Worked(l *tick.Level, at geom.BlockPos, event string) {
	b.of(l).happen(at, event, 0, 0)
}

// Enchanted lets everybody hear an enchanting table.
func (b *Blocks) Enchanted(l *tick.Level, at geom.BlockPos) {
	b.of(l).sound(at, b.sounds.Enchants, 1, b.rand.Float32()*0.1+0.9, 0)
}
