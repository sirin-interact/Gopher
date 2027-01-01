package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	phantomBase  = 6 // damage of larger ones besides their size
	phantomMost  = 64
	phantomGrows = 0.2 // of the smallest for each point of its size

	phantomAside = 16.0 // blocks to each side of it in which it looks for prey
	phantomSight = 64.0
	phantomCats  = 16.0 // blocks that it keeps away from them
	phantomFirst = 19   // ticks until it looks for prey
	phantomWaits = 10   // ticks until it swoops at prey that it has found
	phantomPause = 72   // ticks from a bite to the next swoop
	phantomLoud  = 10
	phantomLow   = 24 // blocks above its prey
	phantomHigh  = 35
	phantomNear  = 5.0 // blocks from the middle of its circle
	phantomFar   = 15.0

	phantomLooks  = 60   // ticks between two looks for prey
	phantomShies  = 20   // ticks between two looks for cats
	phantomSway   = 4    // blocks up and down
	phantomVaries = 250  // one of so many ticks it circles in another way
	phantomAhead  = 0.4  // radians of its circle that it looks ahead
	phantomGlides = 0.28 // blocks per tick
	phantomSwoops = 0.9  // blocks per tick
	phantomEager  = 0.15 // share of the way to its new speed in a tick
	phantomTouch  = 0.2
	phantomWalls  = 5023 // the last version of data in which it bites through corners
	phantomAbove  = 5    // blocks from where one appears that has no prey
)

// Phantom is what only phantoms have.
type Phantom struct {
	Size   int32
	Anchor geom.BlockPos // the middle of its circle

	anchored, swoops, left bool
	rest, looks            int32 // ticks until it swoops, and looks for prey
	wide, high             float64
}

func phantomKind() *species {
	k := monster("phantom", []goal{phantomHunts(1)}, nil)
	k.goals, k.costs, k.act = nil, path.Airy, phantomActs
	k.gills, k.burns = true, true
	k.nature = func() nature { return &Phantom{} }
	k.roams, k.born, k.wounded, k.blow = flies, phantomBorn, phantomFlees, phantomBlow
	k.scale = func(m *Mob) float32 { return 1 + phantomGrows*float32(m.Nature.(*Phantom).Size) }
	return k
}

// load also reads the names of older versions.
func (x *Phantom) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Size = min(max(number(c, "size", number(c, "Size", 0)), 0), phantomMost)
	if x.Anchor, x.anchored = skySpot(c, "anchor_pos"); !x.anchored && c.Has("AX") {
		x.Anchor, x.anchored = geom.BlockPos{X: number(c, "AX", 0), Y: number(c, "AY", 0), Z: number(c, "AZ", 0)}, true
	}
}

func (x *Phantom) save(_ *Entities, c *nbt.Compound) {
	note(c, "size", x.Size, x.Size == 0)
	skyNote(c, "anchor_pos", x.Anchor, x.anchored)
}

func (x *Phantom) show(s *Entities, e *entity.Entity) {
	s.hint(e, "Phantom", "ID_SIZE", x.Size, int32(0))
}

// phantomBlow goes by the size but for the smallest, unless a file or somebody else says how strong it is.
func phantomBlow(s *Entities, _ *entity.Entity, m *Mob, _ *entity.Entity) float32 {
	id, size := s.known.attackDamage, m.Nature.(*Phantom).Size
	points, usual := m.Value(id), m.plain(id)
	if size > 0 && m.Base(id) == usual {
		points += float64(phantomBase+size) - usual
	}
	return float32(points)
}

func phantomBorn(_ *Entities, e *entity.Entity, m *Mob, _ *birth) {
	x := m.Nature.(*Phantom)
	x.Anchor, x.anchored = blockAt(e.Body.Pos), true
	x.Anchor.Y += phantomAbove
}

// phantomHunts looks for the player that is highest up.
func phantomHunts(rank int8) goal {
	return goal{name: "phantom_attack_player", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Phantom)
		if x.looks > 0 || t.e.Age < phantomFirst {
			x.looks = max(x.looks-2, 0)
			return false
		}
		x.looks = phantomLooks
		var best *entity.Entity
		aside := phantomAside + float64(t.b.Size.Width)/2
		for _, p := range t.w.room.players {
			d := p.Body.Pos.Minus(t.b.Pos)
			if t.w.room.set.Phantoms.Fair && !p.weary || max(math.Abs(d.X), math.Abs(d.Z)) > aside {
				continue
			}
			reach := phantomSight * t.visible(p)
			if (best == nil || p.Body.Pos.Y > best.Body.Pos.Y) && d.Squared() <= reach*reach && t.fair(p.Entity) != nil && t.sees(p.Entity) {
				best = p.Entity
			}
		}
		if best == nil {
			return false
		}
		t.aim(best, AtPlayer)
		t.phantomRises(best)
		x.rest = phantomWaits
		return true
	}, stay: func(t *thought) bool {
		o := t.prey()
		return o != nil && between(o.Body.Pos, t.b.Pos) <= phantomSight*phantomSight
	}, end: gives}
}

// phantomRises circles above somebody.
func (t *thought) phantomRises(o *entity.Entity) {
	x := t.m.Nature.(*Phantom)
	x.swoops, x.rest, x.anchored, x.Anchor = false, phantomPause, true, blockAt(o.Body.Pos)
	x.Anchor.Y += phantomLow + phantomSway + t.m.mind.dice.below(phantomHigh-phantomLow-2*phantomSway+1)
}

func phantomActs(t *thought) {
	x, b, o := t.m.Nature.(*Phantom), t.b, t.prey()
	if t.e.Vehicle != 0 {
		return
	}
	if o == nil {
		x.swoops = false
	} else if x.rest--; x.rest <= 0 && !x.swoops {
		x.rest = phantomPause
		if x.swoops = !t.phantomShuns(); x.swoops {
			t.plan(deed{do: phantomCries})
		}
	}
	if x.swoops {
		stuck := t.m.ground.X || t.m.ground.Z || b.OnGround
		switch {
		case entity.Overlap(entity.Grow(b.Box(), phantomTouch, phantomTouch, phantomTouch), o.Body.Box()) && (t.w.s.data.Version.Data <= phantomWalls || t.sees(o)):
			t.phantomRises(o)
			t.plan(deed{do: phantomBites, other: o.ID})
		case stuck, (t.e.Age+int32(t.e.ID))%phantomShies == 0 && t.phantomShuns():
			t.phantomRises(o)
		default:
			to := o.Body.Pos
			to.Y += float64(o.Body.Size.Height) / 2
			t.phantomGoes(to, phantomSwoops)
			return
		}
	}
	t.phantomCircles()
}

func (t *thought) phantomCircles() {
	x, b, d := t.m.Nature.(*Phantom), t.b, &t.m.mind.dice
	if !x.anchored {
		x.Anchor, x.anchored = blockAt(b.Pos), true
	}
	if x.wide == 0 || d.below(phantomVaries) == 0 {
		x.wide = phantomNear + d.share()*(phantomFar-phantomNear)
	}
	if d.below(phantomVaries) == 0 {
		x.high = float64(d.spread(phantomSway))
	}
	if d.below(phantomVaries) == 0 || t.m.ground.X || t.m.ground.Z {
		x.left = !x.left
	}
	mid, turn := middle(x.Anchor), phantomAhead
	if x.left {
		turn = -turn
	}
	sin, cos := math.Sincos(math.Atan2(b.Pos.Z-mid.Z, b.Pos.X-mid.X) + turn)
	t.phantomGoes(geom.Vec3{X: mid.X + cos*x.wide, Y: mid.Y + x.high, Z: mid.Z + sin*x.wide}, phantomGlides)
}

func (t *thought) phantomGoes(to geom.Vec3, pace float64) {
	t.skyHeads(to, pace, phantomEager)
	at := plus(t.b.Pos, t.b.Vel)
	at.Y += float64(t.m.eyes)
	t.lookAt(at, sharpestTurn)
}

// phantomShuns reports whether a cat is close by, which hisses then.
func (t *thought) phantomShuns() bool {
	o := t.closestOf(t.w.s.classes["Cat"], phantomCats, phantomCats, func(o *entity.Entity, _ *Mob) bool {
		return between(o.Body.Pos, t.b.Pos) <= phantomCats*phantomCats
	})
	if o == nil {
		return false
	}
	t.plan(deed{do: phantomHissed, other: o.ID})
	return true
}

func phantomHissed(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.call(o, "hiss")
	}
}

func phantomCries(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.phantom.swoop", phantomLoud, 0.95+s.rand.Float32()*0.1, true)
}

func phantomBites(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	l, at := s.Level(e), blockAt(e.Body.Pos)
	hits(s, e, m, d) // without moving an arm
	s.happen(l, at, "SOUND_PHANTOM_BITE", 0)
}

// phantomFlees sends one that is hurt back up.
func phantomFlees(_ *Entities, _ *entity.Entity, m *Mob, _ *Hit) {
	if x := m.Nature.(*Phantom); x.swoops {
		x.swoops, x.rest = false, phantomPause
	}
}
