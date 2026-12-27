package entities

import (
	"iter"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// touch is what a block does to entities inside of its space.
type touch struct {
	kind   touchKind
	damage float32
	only   int // property that decides whether it hurts, or -1
}

type touchKind uint8

const (
	harmless touchKind = iota
	web
	bush
	snow
	flame
	embers
	spines
	hold    // ends a fall
	hot     // under the feet
	bubbles // carry up or down
)

// How much of its way a thing gets on inside of a block. It stops afterwards.
var (
	webGrip  = geom.Vec3{X: 0.25, Y: float64(float32(0.05)), Z: 0.25}
	snowGrip = geom.Vec3{X: float64(float32(0.9)), Y: 1.5, Z: float64(float32(0.9))}
)

func (s *Entities) readTouches() {
	s.touches = make([]touch, len(s.data.Blocks))
	for i := range s.touches {
		b := &s.data.Blocks[i]
		t := touch{only: -1}
		damage := func() float32 {
			if n, ok := nbt.AsFloat64(b.Extra["fireDamage"]); ok {
				return float32(n)
			}
			return 1
		}
		switch b.Class {
		case "WebBlock":
			t.kind = web
		case "SweetBerryBushBlock":
			t.kind, t.damage, t.only = bush, 1, b.Property("age")
		case "PowderSnowBlock":
			t.kind = snow
		case "FireBlock", "SoulFireBlock":
			t.kind, t.damage = flame, damage()
		case "CampfireBlock":
			t.kind, t.damage, t.only = embers, damage(), b.Property("lit")
		case "CactusBlock":
			t.kind, t.damage = spines, 1
		case "BubbleColumnBlock":
			t.kind, t.only = bubbles, b.Property("drag")
		case "MagmaBlock":
			t.kind, t.damage = hot, 1
		default:
			if s.data.Tagged(blocks, "minecraft:climbable", registry.ID(i)) {
				t.kind = hold
			}
		}
		s.touches[i] = t
	}
}

// felt sums up the touches of all blocks around an entity.
type felt struct {
	grip                          geom.Vec3 // zero when nothing holds it
	flame, embers, spines, thorns float32
	caught                        bool
	up, down                      lift
}

// lift counts the blocks of a bubble column that a thing is in.
type lift struct{ inside, top int }

// carry changes how fast something goes up or down in bubble columns.
func (f *felt) carry(speed float64) float64 {
	for range f.up.inside {
		speed = min(0.7, speed+0.06)
	}
	for range f.up.top {
		speed = min(1.8, speed+0.1)
	}
	for range f.down.top {
		speed = max(-0.9, speed-0.03)
	}
	for range f.down.inside {
		speed = max(-0.3, speed-0.03)
	}
	return speed
}

const (
	touchMargin = 1e-5
	snowCatches = 2.5
	snowHeight  = 0.9 - touchMargin
)

func (s *Entities) feel(b world.Blocks, box geom.AABB, fallen float64) (f felt) {
	for p := range blocksIn(entity.Grow(box, -touchMargin, -touchMargin, -touchMargin)) {
		state, _ := b.Get(p)
		block := s.data.States[state].Block
		t := &s.touches[block]
		switch t.kind {
		case harmless, hot:
			continue
		case web:
			f.grip = webGrip
		case bush:
			if s.value(state, t.only) != "0" {
				f.thorns = t.damage
			}
		case snow:
			// It carries what falls onto it until the next tick.
			if fallen <= snowCatches || box.Min.Y < float64(p.Y)+snowHeight {
				f.grip = snowGrip
			}
		case flame:
			f.flame = max(f.flame, t.damage)
		case embers:
			if s.value(state, t.only) != "false" {
				f.embers = t.damage
			}
		case spines:
			f.spines = t.damage
		case bubbles:
			l := &f.up
			if s.value(state, t.only) == "true" {
				l = &f.down
			}
			if above, _ := b.Get(geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z}); s.open(above) {
				l.top++
			} else {
				l.inside++
			}
		}
		f.caught = f.caught || t.kind == web || t.kind == bush || t.kind == hold
	}
	return f
}

// open reports whether a state is neither solid nor fluid.
func (s *Entities) open(state registry.State) bool {
	info := &s.data.States[state]
	return len(s.data.Shapes[info.Collision]) == 0 && s.data.Fluids[info.Fluid].Amount == 0
}

func (s *Entities) value(state registry.State, prop int) string {
	b := s.data.BlockOf(state)
	if prop < 0 {
		return ""
	}
	return b.Props[prop].Values[b.Index(state, prop)]
}

// touch lets the blocks around a being do what they do.
func (s *Entities) touch(r *room, e *entity.Entity, l *Living) {
	f := s.feel(r.Blocks, e.Body.Box(), l.Fallen)
	if f.caught {
		l.Fallen = 0
	}
	was, burned := l.Fire, l.Fire > 0
	if l.fluids.Lava > 0 {
		s.Ignite(e, lavaFire)
	}
	if f.flame > 0 && !s.Types.Info(e.Type).FireImmune {
		if l.Fire < 0 {
			l.Fire++
			if _, ok := e.Logic.(*Player); ok {
				l.Fire = min(l.Fire+1+s.rand.Int32N(2), 0)
			}
		}
		if l.Fire >= 0 {
			s.Ignite(e, flameFire)
		}
	}
	var lava, floor float32
	if l.fluids.Lava > 0 {
		lava = lavaDamage
	}
	if e.Body.OnGround && !e.Flag(s.known.flags, flagSneaking) {
		floor = s.heat(r.Blocks, e.Body.Pos)
	}
	if p, ok := e.Logic.(*Player); ok && max(math.Abs(p.went.X), math.Abs(p.went.Z)) < scratches {
		f.thorns = 0
	}
	for _, x := range [...]struct {
		name   key.Key
		amount float32
	}{{inFire, f.flame}, {campfire, f.embers}, {cactus, f.spines}, {berryBush, f.thorns}, {hotFloor, floor}, {inLava, lava}} {
		if x.amount > 0 && alive(e) && s.Hurt(e, s.Damage(x.name), x.amount) && alive(e) {
			s.hiss(e, s.Damage(x.name).Type)
		}
	}
	if !alive(e) {
		return
	}
	if l.fluids.Water > 0 {
		l.Fire = min(l.Fire, 0)
		if burned && e.Age-l.hissed >= hissEvery {
			l.hissed = e.Age
			s.play(e, "minecraft:entity.generic.extinguish_fire", 0.7, 1.6+(s.rand.Float32()-s.rand.Float32())*0.4, true)
		}
	}
	if _, ok := e.Logic.(*Player); ok && l.Fire <= 0 && l.Fire <= was {
		l.Fire = -playerFirePause
	}
}

const (
	playerFirePause = 20                      // ticks in flames before a player catches fire
	scratches       = float64(float32(0.003)) // slower movements inside of a bush do not hurt
	soles           = 0.2
)

// heat returns the damage of the block below somebody's feet.
func (s *Entities) heat(b world.Blocks, feet geom.Vec3) float32 {
	feet.Y -= soles
	state, _ := b.Get(blockAt(feet))
	if t := &s.touches[s.data.States[state].Block]; t.kind == hot {
		return t.damage
	}
	return 0
}

// blocksIn yields the blocks that a box reaches into.
func blocksIn(b geom.AABB) iter.Seq[geom.BlockPos] {
	return func(yield func(geom.BlockPos) bool) {
		from, to := blockAt(b.Min), blockAt(b.Max)
		x, y, z := to.X-from.X, to.Y-from.Y, to.Z-from.Z
		if max(x, y, z) > widest {
			return
		}
		for dx := range x + 1 {
			for dy := range y + 1 {
				for dz := range z + 1 {
					if !yield(geom.BlockPos{X: from.X + dx, Y: from.Y + dy, Z: from.Z + dz}) {
						return
					}
				}
			}
		}
	}
}

const widest = 64 // blocks, more than any entity is wide

func blockAt(p geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: int32(math.Floor(p.X)), Y: int32(math.Floor(p.Y)), Z: int32(math.Floor(p.Z))}
}
