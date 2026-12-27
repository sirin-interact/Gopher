package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Falling is the logic of a block that falls.
type Falling struct {
	State  registry.State
	Data   *nbt.Compound // of its block entity
	Ticks  int32
	Hurts  float32 // damage for every block of the fall
	Most   int32
	NoItem bool // it vanishes instead of dropping
}

// Primed is the logic of lit TNT.
type Primed struct {
	Fuse  int32
	Power float32
	By    entity.ID
	State registry.State
}

const (
	gravity     = 0.04
	airDrag     = 0.98
	slowdown    = 0.7
	bounce      = -0.5
	primeFuse   = 80
	blastPower  = 4
	mostFallen  = 600 // ticks until a falling block gives up
	outOfWorld  = 64  // blocks below the world
	longestFall = 100
)

// Track lets the package move an entity it did not make itself, such as one that was loaded.
func (b *Blocks) Track(l *tick.Level, e *entity.Entity) {
	switch e.Logic.(type) {
	case *Falling, *Primed:
		lvl := b.of(l)
		lvl.bodies = append(lvl.bodies, e)
	}
}

// fallsThrough reports whether a falling block does not stop at a state.
func (l *level) fallsThrough(s state) bool {
	return l.b.table.Any(s, registry.Air|registry.Liquid|registry.Replaceable) || l.kind(s).is(fire)
}

// fall turns the block at p into one that falls.
func (l *level) fall(p pos, s state) *Falling {
	b, t := l.b, l.b.table
	at := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y), Z: float64(p.Z) + 0.5}
	f := &Falling{State: t.Put(s, block.Waterlogged, false), Most: 40}
	if was := l.get(p); !b.env.Listener.Touching(nil, l.place(p, was), l.remains(was)) || l.get(p) != was {
		return nil
	}
	e := b.env.Beings.Spawn(l.Level, b.known.falling, at, geom.Vec3{}, f)
	if e == nil {
		return nil
	}
	l.remove(p, notify)
	l.bodies = append(l.bodies, e)
	return f
}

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
		if f := l.fall(p, s); f != nil && l.kind(s).is(anvil) {
			f.Hurts = 2
		}
	}
}

func (b *Blocks) runBodies(*tick.Tick) {
	b.each(func(l *level) {
		// What appears meanwhile moves from the next tick on.
		for _, e := range l.bodies[:len(l.bodies):len(l.bodies)] {
			if e.Removed != entity.Alive || !b.active(l.Level, block.At(e.Body.Pos).Chunk()) {
				continue
			}
			switch g := e.Logic.(type) {
			case *Falling:
				l.runFalling(e, g)
			case *Primed:
				l.runPrimed(e, g)
			}
		}
		l.bodies = slices.DeleteFunc(l.bodies, func(e being) bool { return e.Removed != entity.Alive })
	})
}

func (l *level) runFalling(e being, f *Falling) {
	b, t := l.b, l.b.table
	f.Ticks++
	e.Body.Vel.Y -= gravity
	grounded := b.env.Beings.Move(l.Level, e)
	if e.Removed != entity.Alive {
		return
	}
	p := block.At(e.Body.Pos)
	here := l.get(p)
	soaks := l.kind(f.State).is(concretePowder) && t.Liquid(here) == block.Water
	if !grounded && !soaks {
		if f.Ticks > longestFall && !l.inside(p) || f.Ticks > mostFallen {
			l.loseBody(e, f)
			return
		}
		e.Body.Vel = scale(e.Body.Vel, airDrag)
		return
	}
	if f.Hurts > 0 {
		l.hitBelow(e, f)
	}
	e.Body.Vel = geom.Vec3{X: e.Body.Vel.X * slowdown, Y: e.Body.Vel.Y * bounce, Z: e.Body.Vel.Z * slowdown}
	if l.kind(here).is(movingPiston) {
		return
	}
	l.land(e, f, p, here)
}

// land puts a falling block down again, or lets it drop when there is no room.
func (l *level) land(e being, f *Falling, p pos, here state) {
	b, t := l.b, l.b.table
	s, k := f.State, l.kind(f.State)
	c := &placing{at: p, side: geom.Up}
	fits := t.Any(here, registry.Replaceable|registry.Air) || l.givesWay(p, c)
	under := l.get(block.Next(p, geom.Down))
	hangs := l.fallsThrough(under) && !(k.is(concretePowder) && l.touchesWater(p))
	stays := (k.stands == nil || k.stands(l, p, s)) && !hangs
	if !fits || !stays {
		l.loseBody(e, f)
		return
	}
	s = l.soaked(p, s)
	if k.is(concretePowder) && l.touchesWater(p) {
		s = k.into
	}
	if !b.env.Listener.Touching(e, l.place(p, here), s) || l.get(p) != here {
		b.env.Beings.Remove(l.Level, e)
		return
	}
	if !l.set(p, s, notify) {
		l.loseBody(e, f)
		return
	}
	b.env.Beings.Remove(l.Level, e)
	if f.Data != nil {
		b.SetEntityData(l.Level, p, f.Data)
	}
	if k.is(anvil) {
		l.happen(p, "SOUND_ANVIL_LAND", 0, 0)
	}
}

func (l *level) loseBody(e being, f *Falling) {
	l.b.env.Beings.Remove(l.Level, e)
	if f.NoItem || !l.flag("minecraft:entity_drops") {
		return
	}
	if id := l.b.data.Blocks[l.b.table.Block(f.State)].Item; id > 0 {
		l.b.env.Beings.Pop(l.Level, block.At(e.Body.Pos), one(id))
	}
}

// hitBelow hurts what the block fell on. An anvil breaks a little on the way.
func (l *level) hitBelow(e being, f *Falling) {
	fallen := ceil(l.b.env.Beings.Describe(e).Fallen - 1)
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
	l.Ents.InBox(l.boxOf(e), func(o being) bool {
		if o != e && l.b.env.Beings.Describe(o).Living {
			hit = append(hit, o)
		}
		return true
	})
	for _, o := range hit {
		l.b.env.Beings.Hurt(o, source, damage, e)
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

// prime replaces the TNT at p by a lit one, which has to be gone from the world already or is taken away.
func (l *level) prime(p pos, by being, fuse int32) bool {
	b := l.b
	if !l.flag("minecraft:tnt_explodes") {
		return false
	}
	at := geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y), Z: float64(p.Z) + 0.5}
	turn := b.rand.Float64() * 2 * halfTurn
	logic := &Primed{Fuse: fuse, Power: blastPower}
	if by != nil {
		logic.By = by.ID
	}
	e := b.env.Beings.Spawn(l.Level, b.known.primed, at, geom.Vec3{X: -sin(turn) * 0.02, Y: 0.2, Z: -cos(turn) * 0.02}, logic)
	if e == nil {
		return false
	}
	l.bodies = append(l.bodies, e)
	l.soundAt(at, b.sounds.TntPrimed, 1, 1, 0)
	return true
}

func (l *level) runPrimed(e being, p *Primed) {
	e.Body.Vel.Y -= gravity
	grounded := l.b.env.Beings.Move(l.Level, e)
	if e.Removed != entity.Alive {
		return
	}
	e.Body.Vel = scale(e.Body.Vel, airDrag)
	if grounded {
		e.Body.Vel = geom.Vec3{X: e.Body.Vel.X * slowdown, Y: e.Body.Vel.Y * bounce, Z: e.Body.Vel.Z * slowdown}
	}
	if p.Fuse--; p.Fuse > 0 {
		return
	}
	radius, burning := p.Power, false
	allowed, box := l.b.env.Listener.Priming(e, &radius, &burning), l.boxOf(e)
	l.b.env.Beings.Remove(l.Level, e)
	if allowed {
		at := e.Body.Pos
		at.Y += (box.Max.Y - box.Min.Y) * 0.0625
		l.explode(&explosion{at: at, power: radius, fire: burning, source: e, by: l.Ents.ByID(p.By), decay: l.flag("minecraft:tnt_explosion_drop_decay")})
	}
}

func placedTnt(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) && l.powered(p) && l.prime(p, nil, primeFuse) {
		l.remove(p, notify)
	}
}

func updateTnt(l *level, p pos, _ state, _ registry.ID, _ bool) {
	if l.powered(p) && l.prime(p, nil, primeFuse) {
		l.remove(p, notify)
	}
}

func useTntWith(l *level, p pos, s state, c *Click) result {
	id, k := c.Stack.Item, &l.b.known
	if id != k.flint && id != k.fireCharge {
		return passed
	}
	if !l.b.env.Listener.Igniting(l.place(p, s), ByFlint, c.By.Body(), p) || l.get(p) != s || !l.prime(p, c.By.Body(), primeFuse) {
		return refused
	}
	l.set(p, block.Air, notify)
	if id == k.flint {
		l.wearOut(c, 1)
	} else {
		l.spend(c)
	}
	return done
}

func dugTnt(l *level, p pos, s state, _ *Broken, by Player) {
	if l.b.table.Is(s, block.Unstable) && (by == nil || !by.Creative()) {
		l.prime(p, nil, primeFuse)
	}
}

// blownTnt shortens the fuse of TNT that another explosion lit.
func blownTnt(l *level, p pos, _ state) {
	l.prime(p, nil, l.b.rand.Int32N(primeFuse/4)+primeFuse/8)
}

func scale(v geom.Vec3, by float64) geom.Vec3 {
	return geom.Vec3{X: v.X * by, Y: v.Y * by, Z: v.Z * by}
}
