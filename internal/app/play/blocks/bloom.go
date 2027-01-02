package blocks

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// --- flowers that do something --------------------------------------------------------------------------------------

const (
	bloomSpread = 3 // blocks
	openGlow    = 16545810
	closedGlow  = 6250335
)

// flowering tells whether eyeblossoms are open now at a place. Where nothing is said about it they stay as they are.
func (l *level) flowering(p pos) (open, known bool) {
	x := l.scene(p)
	open, known = l.b.says.blossoms.Value(&x).(bool)
	return open, known
}

func idleBlossom(l *level, _ pos, s state) bool { return l.kind(s).bloom == noBloom }

// bloomKind is set for eyeblossoms, also for those in pots.
type bloomKind uint8

const (
	noBloom bloomKind = iota
	openBloom
	closedBloom
)

// changeBlossom opens or closes a flower, and those around follow. What grows in a pot neither tells others nor hears of them.
func (l *level) changeBlossom(p pos, s state) bool {
	k := l.kind(s)
	open, known := l.flowering(p)
	if !known || k.bloom == noBloom || k.second == block.Air || open == (k.bloom == openBloom) || !l.turn(p, s, k.second, Forms, p) {
		return false
	}
	if l.glow(p, k.bloom == closedBloom); k.tick == nil {
		return true
	}
	for x := int32(-bloomSpread); x <= bloomSpread; x++ {
		for y := int32(-bloomSpread + 1); y < bloomSpread; y++ {
			for z := int32(-bloomSpread); z <= bloomSpread; z++ {
				at := block.Add(p, x, y, z)
				if other := l.get(at); l.kind(other) == k && !l.waits(at, other) {
					far := math.Sqrt(float64(x*x + y*y + z*z))
					least, most := int32(5*far), int32(10*far)
					l.schedule(at, other, least+l.b.rand.Int32N(most-least+1))
				}
			}
		}
	}
	return true
}

// glow shows a spark that rises from a flower that opens or closes.
func (l *level) glow(p pos, opens bool) {
	r, at, color := l.b.rand, block.Middle(p), int32(closedGlow)
	if opens {
		color = openGlow
	}
	far := 0.5 + r.Float64()
	to := geom.Vec3{X: at.X + (r.Float64()-0.5)*far, Y: at.Y + (r.Float64()+1)*far, Z: at.Z + (r.Float64()-0.5)*far}
	l.flies(at, to, color, int32(20*far), 32, false)
}

func randomBlossom(l *level, p pos, s state) {
	closed := l.kind(s).bloom == closedBloom
	if l.changeBlossom(p, s) {
		l.sound(p, oneOf(closed, l.b.sounds.BloomOpensAll, l.b.sounds.BloomClosesAll), 1, 1, 0)
	}
}

func tickBlossom(l *level, p pos, s state) {
	closed := l.kind(s).bloom == closedBloom
	if l.changeBlossom(p, s) {
		l.sound(p, oneOf(closed, l.b.sounds.BloomOpens, l.b.sounds.BloomCloses), 1, 1, 0)
	}
}

func (b *Blocks) learnBlooms() {
	for _, prefix := range [...]string{"", "potted_"} {
		open, ok := b.table.Find(key.MC(prefix + "open_eyeblossom"))
		closed, both := b.table.Find(key.MC(prefix + "closed_eyeblossom"))
		if !ok || !both {
			continue
		}
		one, other := &b.kinds[b.table.Block(open)], &b.kinds[b.table.Block(closed)]
		one.bloom, one.second = openBloom, closed
		other.bloom, other.second = closedBloom, open
	}
}

const roseLasts = 40

func insideRose(l *level, _ pos, _ state, e being) {
	if l.b.env.Rules.Difficulty(l.Level) != 0 && l.b.env.Beings.Describe(e).Living {
		l.b.env.Beings.Afflict(e, "minecraft:wither", 0, roseLasts, false, "WITHER_ROSE")
	}
}

// --- eggs -----------------------------------------------------------------------------------------------------------

const (
	snifferSteps = 3
	snifferLate  = 300
	spawnLeast   = 3600
	spawnMost    = 12000
	mostTadpoles = 5
	ghastStage   = 5000
	ghastWet     = 3 // the last stage before it lives
)

func (l *level) scheduleSniffer(p pos, s state) {
	wait := l.settings.Hatch
	if l.b.table.In(l.get(block.Next(p, geom.Down)), l.b.tags.WarmsEggs) {
		wait = l.settings.WarmHatch
		l.happen(p, "PARTICLES_EGG_CRACK", 0, 0)
	}
	l.schedule(p, s, wait/snifferSteps+l.b.rand.Int32N(snifferLate))
}

func placedSniffer(l *level, p pos, s, _ state, _ bool) { l.scheduleSniffer(p, s) }

func tickSniffer(l *level, p pos, s state) {
	pitch := 0.9 + l.b.rand.Float32()*0.2
	if n := l.b.table.Get(s, block.Hatch); n < 2 {
		l.sound(p, l.b.sounds.SnifferCracks, 0.7, pitch, 0)
		next := l.b.table.With(s, block.Hatch, n+1)
		l.set(p, next, notify)
		if !l.waits(p, next) {
			l.scheduleSniffer(p, next)
		}
		return
	}
	l.sound(p, l.b.sounds.SnifferHatches, 0.7, pitch, 0)
	l.destroy(p, false)
	l.b.env.Beings.Hatch(l.Level, "minecraft:sniffer", block.Middle(p), "EGG")
}

func placedSpawn(l *level, p pos, s, _ state, _ bool) {
	l.schedule(p, s, spawnLeast+l.b.rand.Int32N(spawnMost-spawnLeast))
}

func tickSpawn(l *level, p pos, s state) {
	if !spawnStands(l, p, s) {
		l.destroy(p, false)
		return
	}
	l.destroy(p, false)
	l.sound(p, l.b.sounds.SpawnHatches, 1, 1, 0)
	r := l.b.rand
	for range 2 + r.IntN(mostTadpoles-1) {
		l.b.env.Beings.Hatch(l.Level, "minecraft:tadpole", geom.Vec3{X: float64(p.X) + 0.2 + r.Float64()*0.6, Y: float64(p.Y) - 0.5, Z: float64(p.Z) + 0.2 + r.Float64()*0.6}, "EGG")
	}
}

// followGhast makes the sound of placing. The one of the block itself is empty.
func followGhast(l *level, p pos, s state, _ *placing) {
	l.sound(p, oneOf(l.b.table.Is(s, block.Waterlogged), l.b.sounds.GhastSoaks, l.b.sounds.GhastPlaced), 1, 1, 0)
}

// randomGhast begins the next stage of a ghast that gets wet or dries up.
func randomGhast(l *level, p pos, s state) {
	if t := l.b.table; (t.Is(s, block.Waterlogged) || t.Get(s, block.Hydration) > 0) && !l.waits(p, s) {
		l.schedule(p, s, ghastStage)
	}
}

func tickGhast(l *level, p pos, s state) {
	t := l.b.table
	n := t.Get(s, block.Hydration)
	switch wet := t.Is(s, block.Waterlogged); {
	case wet && n == ghastWet:
		l.remove(p, notify)
		if l.b.env.Beings.Hatch(l.Level, "minecraft:happy_ghast", p.Foot(), "REHYDRATION") {
			l.sound(p, l.b.sounds.GhastRises, 1, 1, 0)
		}
		return
	case wet:
		n++
	case n == 0:
		return
	default:
		n--
	}
	l.sound(p, l.b.sounds.GhastChanges, 1, 1, 0)
	l.set(p, t.With(s, block.Hydration, n), notify)
	l.noiseAt(noise.BlockChange, p, nil, s)
}

// --- statues --------------------------------------------------------------------------------------------------------

const poses = 4

func useStatue(l *level, p pos, s state, c *Click) result {
	if c.By.Spectator() {
		return passed
	}
	if l.b.isTool(c.Stack.Item, "axes") {
		return l.reviveStatue(p, c)
	}
	if c.Stack.Item == l.b.known.honeycomb {
		if waxes, _ := l.chosen(l.b.transforms[honeycombs], p, c.Side); waxes != nil {
			return passed
		}
	}
	l.sound(p, l.b.sounds.StatuePoses, 1, 1, 0)
	l.set(p, l.b.table.With(s, block.Pose, (l.b.table.Get(s, block.Pose)+1)%poses), notify)
	return done
}

// reviveStatue lets the golem out of a statue on which an axe finds neither wax nor rust.
func (l *level) reviveStatue(p pos, c *Click) result {
	s := l.get(p)
	if l.b.data.BlockOf(s).Class != "WeatheringCopperGolemStatueBlock" || l.b.younger[l.b.table.Block(s)] != registry.None || !c.By.Allowed(p, block.Air) {
		return passed
	}
	var name any
	if e := l.entity(p); e != nil {
		name, _ = e.Extra.Get("CustomName")
		if name == nil {
			parts, _ := e.Extra.Compound("components")
			name, _ = parts.Get("minecraft:custom_name")
		}
	}
	at := p.Foot()
	if !l.b.env.Listener.Touching(c.By.Body(), l.place(p, s), block.Air) || l.get(p) != s || !l.b.env.Beings.Revive(l.Level, at, yawOf(l.b.table.Facing(s)), name) {
		return refused
	}
	l.swap(p, s, l.remains(s), notify)
	l.wearOut(c, 1)
	return ByBlock // and does not count as a use of the axe
}

func statueMeasure(l *level, _ pos, s state) int { return l.b.table.Get(s, block.Pose) + 1 }

// --- bone meal ------------------------------------------------------------------------------------------------------

// feedSpread lets a plant put another one beside it.
func feedSpread(l *level, p pos, s state, by Player) bool { return l.sproutBeside(p, s, s, by) }

const roomAsked = 775 // the only protocol in which dry grass and berry bushes take no bone meal below other blocks

func (l *level) feedsBelow(above pos) bool {
	return l.b.data.Version.Protocol != roomAsked || l.b.table.Any(l.get(above), registry.Air)
}

func feedBerries(l *level, p pos, s state, by Player) bool {
	return l.feedsBelow(block.Next(p, geom.Up)) && feedOne(l, p, s, by)
}

func feedDryGrass(l *level, p pos, s state, by Player) bool {
	tall, ok := l.b.table.Find("minecraft:tall_dry_grass")
	return ok && l.feedsBelow(block.Next(p, geom.Up)) && l.fertilized(p, s, by, Change{p, tall})
}

func feedTallDryGrass(l *level, p pos, s state, by Player) bool {
	short, ok := l.b.table.Find("minecraft:short_dry_grass")
	return ok && l.feedsBelow(block.Next(p, geom.Up)) && l.sproutBeside(p, s, short, by)
}

func (l *level) sproutBeside(p pos, s, sprout state, by Player) bool {
	first := l.b.rand.IntN(4)
	for i := range 4 {
		at := block.Next(p, block.Sides[(first+i)%4])
		if l.air(at) && l.inside(at) && onGround(l, at, sprout) {
			return l.fertilized(p, s, by, Change{at, sprout})
		}
	}
	return false
}

const halvesAsked = 779 // first protocol in which the lower half of a small dripleaf alone takes no bone meal

// feedSmallDripleaf makes a big dripleaf of a small one.
func feedSmallDripleaf(l *level, p pos, s state, by Player) bool {
	t := l.b.table
	if t.Get(s, block.Half) == block.Upper {
		p = block.Next(p, geom.Down)
		if s = l.get(p); !l.kind(s).is(tall) {
			return false
		}
	}
	if l.b.data.Version.Protocol >= halvesAsked && !l.kind(l.get(block.Next(p, geom.Up))).is(tall) {
		return false
	}
	leaf, ok := t.Find("minecraft:big_dripleaf")
	stem, both := t.Find("minecraft:big_dripleaf_stem")
	if !ok || !both {
		return false
	}
	height, room := int32(2+l.b.rand.IntN(4)), int32(1)
	for room < height {
		if at := block.Far(p, geom.Up, room); !l.inside(at) || l.kind(l.get(at)) != l.kind(s) && !l.air(at) && l.b.table.Liquid(l.get(at)) != block.Water {
			break
		}
		room++
	}
	var changes []Change
	for i := range room {
		part := stem
		if i == room-1 {
			part = leaf
		}
		at := block.Far(p, geom.Up, i)
		changes = append(changes, Change{at, t.Put(t.Turn(part, t.Facing(s)), block.Waterlogged, t.Liquid(l.get(at)) == block.Water)})
	}
	return l.fertilized(p, s, by, changes...)
}

// feedMangrove lets a propagule hang below the leaves. At the bottom of the world it is lost in all versions.
func feedMangrove(l *level, p pos, s state, by Player) bool {
	at := block.Next(p, geom.Down)
	young, ok := l.b.table.Find("minecraft:mangrove_propagule")
	return ok && l.air(at) && l.fertilized(p, s, by, Change{at, l.b.table.With(l.b.table.Put(young, block.Hanging, true), block.Age, 0)})
}

// feedLichen lets lichen cover one more side of its place, or a wall beside it.
func feedLichen(l *level, p pos, s state, by Player) bool {
	t := l.b.table
	first := l.b.rand.IntN(6)
	if s == t.Default(t.Block(s)) { // commands can set it without any side
		return false
	}
	for i := range 6 {
		side := face((first + i) % 6)
		if !t.Is(s, block.SideProperty(side)) && l.clings(p, side) {
			return l.fertilized(p, s, by, Change{p, t.Put(s, block.SideProperty(side), true)})
		}
	}
	for i := range 36 {
		way, side := face((first+i)%6), face(i/6)
		at := block.Next(p, way)
		there := l.get(at)
		wet := l.b.is(there, l.b.known.water) && t.Fluid(there).Source
		if t.Is(s, block.SideProperty(side)) && way != side && way != block.Opposite(side) && (t.Any(there, registry.Air) || wet) && l.clings(at, side) {
			next := t.Put(t.Put(t.Default(t.Block(s)), block.SideProperty(side), true), block.Waterlogged, wet)
			return l.fertilized(p, s, by, Change{at, next})
		}
	}
	return false
}

// --- rain in cauldrons ----------------------------------------------------------------------------------------------

const (
	rainFills = 0.05
	snowFills = 0.1
)

// isPot reports whether rain or snow can fill a block.
func (b *Blocks) isPot(s state) bool {
	k := &b.known
	return b.is(s, k.cauldron) || b.is(s, k.waterCauldron) || b.is(s, k.snowyPot)
}

// fillFromSky lets rain or snow into a cauldron.
func (l *level) fillFromSky(p pos, snows bool) {
	k, t := &l.b.known, l.b.table
	pot, chance := k.waterCauldron, float32(rainFills)
	if snows {
		pot, chance = k.snowyPot, snowFills
	}
	s := l.get(p)
	if pot == block.Air || !l.b.is(s, k.cauldron) && !l.b.is(s, pot) || !l.chance(chance) {
		return
	}
	next := t.With(pot, block.Level, 1)
	if !l.b.is(s, k.cauldron) {
		next = t.With(s, block.Level, min(t.Get(s, block.Level)+1, t.Most(s, block.Level)))
	}
	if l.set(p, next, notify) {
		l.noiseAt(noise.BlockChange, p, nil, next)
	}
}
