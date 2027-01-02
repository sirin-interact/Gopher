package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Falling is the logic of a block that falls.
type Falling struct {
	State  registry.State
	Data   *nbt.Compound // of its block entity
	Ticks  int32
	Hurts  float32 // damage for every block of the fall
	Most   int32
	NoItem bool // it vanishes instead of dropping
	Never  bool // it does not turn into a block again
	Lasts  bool // it does not give up after some time

	fallen float64 // blocks since it started
	grip   geom.Vec3
	table  *block.Table
}

// Falls returns the block that falls.
func (f *Falling) Falls() registry.State { return f.State }

// Primed is the logic of lit TNT.
type Primed struct {
	Fuse  int32
	Power float32
	By    entity.UUID // zero when nobody lit it
	State registry.State
	Fire  bool // the explosion leaves fire

	passed bool // through a portal or another way to a new place
	grip   geom.Vec3
	table  *block.Table
}

const (
	gravity     = 0.04
	airDrag     = 0.98
	slowdown    = 0.7
	bounce      = -0.5
	primeFuse   = 80
	blastPower  = 4
	mostFallen  = 600 // ticks until a falling block gives up
	longestFall = 100
	endOfFall   = 64 // blocks below the level, for those that do not give up

	savedLasts = "Gopher.Lasts"
)

// Track takes over a falling block, lit TNT or an item that hangs in the air, which was loaded or made by a plugin, which may have set its logic already.
func (b *Blocks) Track(l *tick.Level, e *entity.Entity) {
	if e.Type != b.known.falling && e.Type != b.known.primed && e.Type != b.known.omen {
		return
	}
	switch g := e.Logic.(type) {
	case *Falling:
		g.table = b.table
	case *Primed:
		g.table = b.table
		b.showFuse(e, g)
	case *Omen:
	default:
		b.readBody(e, e.Extra)
	}
	if lvl := b.of(l); !slices.Contains(lvl.bodies, e) {
		lvl.bodies = append(lvl.bodies, e)
	}
}

func (b *Blocks) readBody(e *entity.Entity, saved *nbt.Compound) {
	switch e.Type {
	case b.known.omen:
		e.Logic = readOmen(saved)
	case b.known.primed:
		p := readPrimed(b.table, saved)
		e.Logic = p
		b.showFuse(e, p)
	default:
		e.Logic = readFalling(b.table, saved)
	}
}

func decimal(saved *nbt.Compound, name string, fallback float64) float64 {
	if n, ok := saved.Float64(name); ok && !math.IsNaN(n) {
		return n
	}
	return fallback
}

func readOmen(saved *nbt.Compound) *Omen {
	after, _ := saved.Int64(savedOmen)
	return &Omen{After: after}
}

func readPrimed(t *block.Table, saved *nbt.Compound) *Primed {
	p := &Primed{
		Fuse: int32(decimal(saved, "fuse", primeFuse)), Power: float32(min(max(decimal(saved, "yield", decimal(saved, "explosion_power", blastPower)), 0), 128)),
		State: stateOr(t, saved, "block_state", "minecraft:tnt"), table: t,
	}
	p.Fire, _ = saved.Bool("incendiary")
	owner, _ := saved.Get("owner")
	p.By, _ = entity.ReadUUID(owner)
	return p
}

func readFalling(t *block.Table, saved *nbt.Compound) *Falling {
	f := &Falling{
		State: stateOr(t, saved, "BlockState", "minecraft:sand"), Ticks: int32(decimal(saved, "Time", 0)), Hurts: float32(decimal(saved, "FallHurtAmount", 0)),
		Most: int32(decimal(saved, "FallHurtMax", 40)), fallen: min(decimal(saved, "fall_distance", 0), math.MaxInt32), table: t,
	}
	f.Data, _ = saved.Compound("TileEntityData")
	f.Never, _ = saved.Bool("CancelDrop")
	f.Lasts, _ = saved.Bool(savedLasts)
	if drops, ok := saved.Bool("DropItem"); ok {
		f.NoItem = !drops
	}
	return f
}

// stateOr is readState for something that is usual when nothing is said.
func stateOr(t *block.Table, saved *nbt.Compound, name string, usual key.Key) state {
	if s, ok := t.Find(usual); ok && !saved.Has(name) {
		return s
	}
	return readState(t, saved, name)
}

// Reread takes over data that somebody has written. What no file has stays.
func (f *Falling) Reread(saved *nbt.Compound) {
	now := readFalling(f.table, saved)
	now.grip = f.grip
	*f = *now
}

func (p *Primed) Reread(saved *nbt.Compound) {
	now := readPrimed(p.table, saved)
	now.passed, now.grip = p.passed, p.grip
	*p = *now
}

func (o *Omen) Reread(saved *nbt.Compound) { o.After = readOmen(saved).After }

// Save writes the logic of a falling block into the saved form of its entity.
func (f *Falling) Save(into *nbt.Compound) {
	into.Put("BlockState", f.table.Data.SaveState(f.State)).Put("Time", f.Ticks).PutBool("DropItem", !f.NoItem).PutBool("HurtEntities", f.Hurts > 0).
		PutBool("CancelDrop", f.Never).Put("FallHurtAmount", f.Hurts).Put("FallHurtMax", f.Most).Put("fall_distance", f.fallen)
	if f.Data != nil {
		into.Put("TileEntityData", f.Data)
	}
}

func (p *Primed) Save(into *nbt.Compound) {
	into.Put("fuse", int16(min(max(p.Fuse, 0), math.MaxInt16))).Put("explosion_power", p.Power).Put("block_state", p.table.Data.SaveState(p.State))
	into.Delete("yield") // of a plugin, it would win over a power that is written later
	if p.By != (entity.UUID{}) {
		into.Put("owner", p.By.Ints())
	}
}

// drag pulls a body down by the gravity of one tick.
func (l *level) drag(e being) {
	if slot := int(l.b.known.hovers); slot < len(e.Meta) {
		if hovers, _ := e.Meta[slot].(bool); hovers {
			return
		}
	}
	e.Body.Vel.Y -= gravity
}

var stiff = entity.Traits{Gravity: gravity, Drag: airDrag}

// move moves a body by its speed, or by a part of it where something like a cobweb holds it. It fails while not everything around is loaded.
func (l *level) move(e being, grip *geom.Vec3) (grounded, ok bool) {
	held := *grip != geom.Vec3{}
	if held {
		e.Body.Vel = geom.Vec3{X: e.Body.Vel.X * grip.X, Y: e.Body.Vel.Y * grip.Y, Z: e.Body.Vel.Z * grip.Z}
	}
	c, ok := l.space.Move(&e.Body, &stiff)
	if !ok {
		return false, false
	}
	if c.Sprung && e.Type == l.b.known.falling && l.b.data.BlockOf(l.get(c.Spring)).Class == "ShelfMushroomBlock" { // lit TNT is silent
		l.sound(c.Spring, l.b.sounds.MushroomBounces, 1, 1, 0)
	}
	if held {
		e.Body.Vel, *grip = geom.Vec3{}, geom.Vec3{}
	}
	e.Next = e.Body
	l.Ents.Moved(e)
	return e.Body.OnGround, true
}

// trodden tells the block below a falling block or lit TNT that it stands there. It reports whether that is still so.
func (l *level) trodden(e being) bool {
	at := e.Body.Pos
	l.b.Step(l.Level, block.At(geom.Vec3{X: at.X, Y: at.Y - sole, Z: at.Z}), e)
	return e.Removed == entity.Alive && e.Body.Pos == at
}

const sole = 0.2 // how far below the feet the block is that carries somebody

// shove moves an entity against its will, as far as blocks let it. It keeps its own speed.
func (l *level) shove(e being, way geom.Vec3) (c entity.Contact, moved bool) {
	if e.Body.Size == (entity.Size{}) || l.b.env.Beings.Dislodge(e) {
		return c, false
	}
	was, traits := e.Body, stiff
	traits.By = e
	if c, moved = l.space.MoveBy(&e.Body, way, &traits); !moved {
		return c, false
	}
	e.Body.Vel, e.Body.OnGround = was.Vel, was.OnGround
	e.Next.Pos = e.Body.Pos
	l.Ents.Moved(e)
	return c, true
}

func (l *level) setSpeed(e being, v geom.Vec3) { e.Body.Vel, e.Next.Vel = v, v }

// fling gives an entity a speed of one block per tick in a direction, like slime does.
func (l *level) fling(e being, way face) {
	v, to := e.Body.Vel, block.Toward(way)
	switch block.AxisOf(way) {
	case block.AxisX:
		v.X = to.X
	case block.AxisY:
		v.Y = to.Y
	default:
		v.Z = to.Z
	}
	l.setSpeed(e, v)
}

// fallsThrough reports whether a falling block does not stop at a state.
func (l *level) fallsThrough(s state) bool {
	return l.b.table.Any(s, registry.Air|registry.Liquid|registry.Replaceable) || l.kind(s).is(fire)
}

// fall turns the block at p into one that falls.
func (l *level) fall(p pos, s state) *Falling {
	b, t := l.b, l.b.table
	at := p.Foot()
	f := &Falling{State: t.Put(s, block.Waterlogged, false), Most: 40, table: t}
	was := l.get(p)
	if !b.env.Listener.Touching(nil, l.place(p, was), l.remains(was)) || l.get(p) != was {
		return nil
	}
	e := b.env.Beings.Spawn(l.Level, b.known.falling, at, geom.Vec3{}, f)
	if l.get(p) != was { // or there would be two of it
		l.takeBack(e)
		return nil
	}
	if l.remove(p, notify); e == nil { // somebody has refused what the block was to become
		return nil
	}
	l.bodies = append(l.bodies, e)
	return f
}

const fallsExactly = 776 // first protocol in which the depth of a fall is not rounded in each tick

const fallDelay = 2

func placedFalling(l *level, p pos, s, _ state, _ bool) { l.schedule(p, s, l.kind(s).fallDelay()) }

func (k *kind) fallDelay() int32 {
	if k.is(dragonEgg) {
		return 5
	}
	return fallDelay
}

func shapeFalling(l *level, p pos, s state, _ face, _ state) state {
	l.schedule(p, s, l.kind(s).fallDelay())
	return s
}

func tickFalling(l *level, p pos, s state) {
	if p.Y >= l.Dim.MinY && l.fallsThrough(l.get(block.Next(p, geom.Down))) {
		switch f, k := l.fall(p, s), l.kind(s); {
		case f == nil:
		case k.is(anvil):
			f.Hurts = 2
		case l.b.table.Has(s, block.Dusted):
			f.Never = true
		}
	}
}

func (b *Blocks) runBodies(*tick.Tick) {
	b.each(func(l *level) {
		lit := 0
		// What appears meanwhile moves from the next tick on.
		for _, e := range l.bodies[:len(l.bodies):len(l.bodies)] {
			if e.Removed != entity.Alive {
				continue
			}
			if !b.active(l.Level, block.At(e.Body.Pos).Chunk()) {
				continue
			}
			switch g := e.Logic.(type) {
			case *Falling:
				l.runFalling(e, g)
			case *Omen:
				l.runOmen(e, g)
			case *Primed:
				if lit++; l.settings.MostTNT <= 0 || lit <= l.settings.MostTNT {
					l.runPrimed(e, g)
				}
			}
		}
		l.bodies = slices.DeleteFunc(l.bodies, func(e being) bool { return e.Removed != entity.Alive })
	})
}

func (l *level) runFalling(e being, f *Falling) {
	t := l.b.table
	f.Ticks++
	l.drag(e)
	from := e.Body.Pos
	was := from.Y
	if f.Lasts && was < float64(l.Dim.MinY-endOfFall) {
		l.b.env.Beings.Erase(e, "OUT_OF_WORLD")
		return
	}
	grounded, ok := l.move(e, &f.grip)
	if !ok {
		return
	}
	at := e.Body.Pos
	l.b.Through(l.Level, e, from, at)
	if f.grip = l.feel(e); e.Removed != entity.Alive || e.Body.Pos != at {
		return
	}
	if high := l.settings.FallCeiling; high != nil && e.Body.Pos.Y > float64(*high) {
		l.loseBody(e, f)
		return
	}
	if grounded && !l.trodden(e) {
		return
	}
	step := max(was-e.Body.Pos.Y, 0)
	if l.b.data.Version.Protocol < fallsExactly {
		step = float64(float32(step)) // which decides about a whole block
	}
	f.fallen += step
	if grounded && !l.thuds(e, was) {
		return
	}
	p := block.At(e.Body.Pos)
	here := l.get(p)
	soaks := l.kind(f.State).is(concretePowder) && t.Liquid(here) == block.Water
	if !grounded && !soaks {
		if !f.Lasts && (f.Ticks > longestFall && !l.inside(p) || f.Ticks > mostFallen) {
			l.loseBody(e, f)
			return
		}
		e.Body.Vel = e.Body.Vel.Times(airDrag)
		return
	}
	if f.Hurts > 0 {
		if l.hitBelow(e, f); e.Removed != entity.Alive {
			return
		}
		here = l.get(p)
	}
	e.Body.Vel = geom.Vec3{X: e.Body.Vel.X * slowdown, Y: e.Body.Vel.Y * bounce, Z: e.Body.Vel.Z * slowdown}
	if l.kind(here).is(movingPiston) {
		return
	}
	if f.Never {
		l.b.env.Beings.Erase(e, "DESPAWN")
		l.showCrumbs(e, f, p)
		return
	}
	l.land(e, f, p, here)
}

// showCrumbs shows how suspicious sand and gravel break where they land.
func (l *level) showCrumbs(e being, f *Falling, p pos) {
	if l.b.table.Has(f.State, block.Dusted) {
		l.b.showBreak(l, p, f.State, 0)
		l.noiseAt(noise.BlockDestroy, p, e, f.State)
	}
}

// land puts a falling block down again, or lets it drop when there is no room.
func (l *level) land(e being, f *Falling, p pos, here state) {
	b, t := l.b, l.b.table
	s, k := f.State, l.kind(f.State)
	c := &placing{at: p, side: geom.Up}
	fits := t.Any(here, registry.Replaceable|registry.Air) || l.givesWay(p, c)
	under := l.get(block.Next(p, geom.Down))
	hangs := l.fallsThrough(under) && !(k.is(concretePowder) && l.touchesWater(p))
	stays := (k.stands == nil || k.stands(l, p, s)) && !hangs && !(k.is(spike) && !spikeStands(l, p, s))
	if !fits || !stays {
		l.loseBody(e, f)
		if k.thud != "" {
			l.happen(p, k.thud, 0, 0)
		}
		l.showCrumbs(e, f, p)
		return
	}
	s = l.soaked(p, s)
	if k.is(concretePowder) && l.touchesWater(p) {
		s = k.into
	}
	if !b.env.Listener.Touching(e, l.place(p, here), s) || l.get(p) != here {
		l.b.env.Beings.Erase(e, "DESPAWN")
		return
	}
	if !l.setWith(p, s, notify, func() {
		if f.Data != nil {
			b.SetEntityData(l.Level, p, f.Data)
		}
	}) {
		l.loseBody(e, f)
		return
	}
	l.b.env.Beings.Erase(e, "DESPAWN")
	if k.is(anvil) {
		l.happen(p, "SOUND_ANVIL_LAND", 0, 0)
	}
}

func (l *level) loseBody(e being, f *Falling) {
	l.b.env.Beings.Erase(e, "DROP")
	if f.NoItem || !l.flag("minecraft:entity_drops") {
		return
	}
	if id := l.b.data.Blocks[l.b.table.Block(f.State)].Item; id > 0 {
		l.toss(block.At(e.Body.Pos), one(id))
	}
}

// hitBelow hurts what the block fell on. An anvil breaks a little on the way.
func (l *level) hitBelow(e being, f *Falling) {
	fallen := ceil(f.fallen - 1)
	if fallen <= 0 {
		return
	}
	damage := min(float32(fallen)*f.Hurts, float32(f.Most))
	source := key.Key("minecraft:falling_block")
	if l.kind(f.State).is(anvil) {
		source = "minecraft:falling_anvil"
	} else if l.kind(f.State).is(spike) {
		source = "minecraft:falling_stalactite"
	}
	var hit []being
	l.Ents.InBox(e.Body.Box(), func(o being) bool {
		if o != e && l.b.env.Beings.Describe(o).Living {
			hit = append(hit, o)
		}
		return true
	})
	for _, o := range hit {
		if l.has(o) {
			l.b.env.Beings.Hurt(o, source, damage, nil, e)
		}
	}
	if l.kind(f.State).is(anvil) && damage > 0 && l.chance(0.05+float32(fallen)*0.05) {
		if next := l.kind(f.State).second; next != block.Air {
			f.State = l.b.table.Copy(f.State, next)
		} else {
			f.NoItem = true
			f.State = block.Air
		}
	}
}

// --- TNT ------------------------------------------------------------------------------------------------------------

// lights asks before TNT is lit.
func (l *level) lights(p pos, s state, why Fuse, by being, from pos) bool {
	return !l.flag("minecraft:tnt_explodes") || l.b.env.Listener.Lighting(l.place(p, s), why, by, from) && l.get(p) == s
}

// takeBack erases what a block was about to become, if that has come at all.
func (l *level) takeBack(e being) {
	if e != nil {
		l.b.env.Beings.Erase(e, "DESPAWN")
	}
}

// detonate replaces the TNT at p by a lit one. When somebody refuses that one, the block is gone all the same. It is false when a listener has put
// something else there.
func (l *level) detonate(p pos, s state, by being) bool {
	if !l.flag("minecraft:tnt_explodes") {
		return false
	}
	e := l.prime(p, by, primeFuse)
	if l.get(p) != s { // or there would be two of it
		l.takeBack(e)
		return false
	}
	l.remove(p, notify)
	return true
}

// Travels remembers that it was teleported. Its explosion leaves Nether portals alone then, so that none breaks the one it came through.
func (p *Primed) Travels() { p.passed = true }

// prime brings lit TNT, or returns nil. The block has to be gone from the world already.
func (l *level) prime(p pos, by being, fuse int32) being {
	b := l.b
	if !l.flag("minecraft:tnt_explodes") {
		return nil
	}
	at := p.Foot()
	turn := b.rand.Float64() * 2 * halfTurn
	logic := &Primed{Fuse: fuse, Power: blastPower, State: b.known.tnt, table: b.table}
	if by != nil {
		logic.By = by.UUID
	}
	e := b.env.Beings.Spawn(l.Level, b.known.primed, at, geom.Vec3{X: -sin(turn) * 0.02, Y: 0.2, Z: -cos(turn) * 0.02}, logic)
	if e == nil {
		return nil
	}
	b.showFuse(e, logic)
	l.bodies = append(l.bodies, e)
	l.soundAt(at, b.sounds.TntPrimed, 1, 1, 0)
	l.noise(noise.PrimeFuse, at, by, 0)
	return e
}

// showFuse tells clients what is unusual about lit TNT. They count the fuse down themselves, and take the TNT away when it is over.
func (b *Blocks) showFuse(e being, p *Primed) {
	if k := &b.known; k.fuse != entity.NoSlot && p.Fuse != primeFuse {
		e.Set(k.fuse, p.Fuse)
	}
	if k := &b.known; k.fused != entity.NoSlot && p.State != k.tnt {
		e.Set(k.fused, p.State)
	}
}

const quietSand = 779 // first protocol in which falling blocks land under water in silence, as lit TNT does in all

// thuds tells of somebody on the ground that was higher before, and reports whether it is still there then.
func (l *level) thuds(e being, was float64) bool {
	if at := block.At(e.Body.Pos); was > e.Body.Pos.Y {
		if wet := l.b.table.Liquid(l.get(at)) == block.Water; !wet || e.Type == l.b.known.falling && l.b.data.Version.Protocol < quietSand {
			l.noise(noise.HitGround, e.Body.Pos, e, l.get(block.Next(at, geom.Down)))
		}
	}
	return e.Removed == entity.Alive
}

func (l *level) runPrimed(e being, p *Primed) {
	was := e.Body.Pos.Y
	l.drag(e)
	grounded, ok := l.move(e, &p.grip)
	if !ok {
		return
	}
	if p.grip = l.feel(e); e.Removed != entity.Alive || grounded && (!l.trodden(e) || !l.thuds(e, was)) {
		return
	}
	if high := l.settings.TNTCeiling; high != nil && e.Body.Pos.Y > float64(*high) {
		l.b.env.Beings.Erase(e, "OUT_OF_WORLD")
		return
	}
	e.Body.Vel = e.Body.Vel.Times(airDrag)
	if grounded {
		e.Body.Vel = geom.Vec3{X: e.Body.Vel.X * slowdown, Y: e.Body.Vel.Y * bounce, Z: e.Body.Vel.Z * slowdown}
	}
	if p.Fuse--; p.Fuse > 0 {
		// Flowing water carries it away.
		if !l.settings.AnchoredTNT {
			wet := l.space.Immerse(&e.Body, e.Body.Size.Height)
			wet.Push(&e.Body.Vel, l.fastLava(), false)
		}
		e.Next = e.Body
		return
	}
	radius, burning := p.Power, p.Fire
	if l.b.env.Listener.Priming(e, &radius, &burning) && e.Removed == entity.Alive {
		at := e.Body.Pos
		at.Y += float64(e.Body.Size.Height) * 0.0625
		l.explode(&explosion{at: at, power: radius, fire: burning, source: e, by: l.Ents.ByUUID(p.By), decay: l.flag("minecraft:tnt_explosion_drop_decay")})
	}
	l.b.env.Beings.Erase(e, "EXPLODE")
}

func placedTnt(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) && l.powered(p) && l.lights(p, s, FuseBySignal, nil, Nowhere) {
		l.detonate(p, s, nil)
	}
}

func updateTnt(l *level, p pos, s state, _ registry.ID, _ bool) {
	if l.powered(p) && l.lights(p, s, FuseBySignal, nil, Nowhere) {
		l.detonate(p, s, nil)
	}
}

func useTntWith(l *level, p pos, s state, c *Click) result {
	id, k := c.Stack.Item, &l.b.known
	if id != k.flint && id != k.fireCharge {
		return passed
	}
	if !l.flag("minecraft:tnt_explodes") { // then it is a block like others, and the fire goes beside it
		c.By.Send(&out.SystemChat{Text: text.Text{Value: nbt.NewCompound().Put("translate", "block.minecraft.tnt.disabled")}, ActionBar: true})
		return passed
	}
	if !l.lights(p, s, FuseByPlayer, c.By.Body(), Nowhere) || id == k.fireCharge && !c.pays() || !l.detonate(p, s, c.By.Body()) {
		return refused
	}
	spark := ByFireball
	if id == k.flint {
		spark = ByFlint
		l.wearOut(c, 1)
	} else {
		l.spend(c)
	}
	if l.b.data.Version.Protocol >= hearsFlint {
		l.strikes(p, spark, c.By)
	}
	return done
}

func struckTnt(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	if by == nil || !l.b.env.Beings.Describe(by).Burning || !l.b.env.Beings.ShotMayGrief(by) || !l.b.env.Listener.Touching(by, l.place(p, s), block.Air) || l.get(p) != s {
		return
	}
	if l.lights(p, s, FuseByProjectile, by, Nowhere) {
		l.detonate(p, s, by)
	}
}

func dugTnt(l *level, p pos, s state, _ *Broken, by Player) {
	if !l.b.table.Is(s, block.Unstable) || by != nil && by.Creative() {
		return
	}
	var who being
	if by != nil {
		who = by.Body()
	}
	if l.lights(p, l.get(p), FuseByDigging, who, Nowhere) {
		l.prime(p, nil, primeFuse)
	}
}

// blownTnt shortens the fuse of TNT that another explosion lit, and which belongs to the same one.
func blownTnt(l *level, p pos, _ state, broken *Broken) {
	l.prime(p, broken.By, l.b.rand.Int32N(primeFuse/4)+primeFuse/8)
}
