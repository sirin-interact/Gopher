package entities

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// limbs are the parts of a big being, seen from its feet.
var limbs = []geom.AABB{
	{Min: geom.Vec3{X: -0.5, Y: 1, Z: 6}, Max: geom.Vec3{X: 0.5, Y: 2, Z: 7}}, {Min: geom.Vec3{X: -2.5, Y: 0, Z: -3}, Max: geom.Vec3{X: 2.5, Y: 3, Z: 2}},
	{Min: geom.Vec3{X: 2.5, Y: 2, Z: -2}, Max: geom.Vec3{X: 6.5, Y: 4, Z: 2}}, {Min: geom.Vec3{X: -1, Y: 1, Z: -7}, Max: geom.Vec3{X: 1, Y: 3, Z: -5}},
}

// giant is a being with parts that does nothing by itself.
func (b *lab) giant(at geom.Vec3) (*entity.Entity, *Mob) {
	e, m := b.put("cow", at.X, at.Y, at.Z)
	m.kind, m.Parts = nil, make([]geom.AABB, len(limbs))
	e.Body.Size = entity.Size{Width: 16, Height: 8}
	b.carry(e, m, geom.Vec3{})
	return e, m
}

func (b *lab) carry(e *entity.Entity, m *Mob, by geom.Vec3) {
	e.Body.Pos = plus(e.Body.Pos, by)
	e.Next = e.Body
	for i, p := range limbs {
		m.Parts[i] = geom.AABB{Min: plus(p.Min, e.Body.Pos), Max: plus(p.Max, e.Body.Pos)}
	}
	b.level.Ents.Moved(e)
}

// crosses looks at many points of a line, without the help of Clip.
func crosses(boxes []geom.AABB, margin float64, from, way geom.Vec3, long float64) bool {
	for d := 0.0; d < long; d += 0.01 {
		at := plus(from, overlay(way, d, d, d))
		for _, b := range boxes {
			if entity.Overlap(entity.Grow(b, margin, margin, margin), geom.AABB{Min: at, Max: at}) {
				return true
			}
		}
	}
	return false
}

func TestArrowsHitPartsOnly(t *testing.T) {
	b := newLab(t, nil)
	e, m := b.giant(geom.Vec3{X: 0.5, Y: 90, Z: 0.5})
	p, _ := b.join("Anna", 60.5, 80, 0.5)
	w := &b.workers[0]
	w.enter(b.Entities, b.roomOf(e))
	hits, misses := 0, 0
	for turn := range 32 {
		for _, height := range []float64{0.5, 1.5, 2.5, 3.5, 6} {
			sin, cos := math.Sincos(float64(turn) * math.Pi / 16)
			way, side := geom.Vec3{X: sin, Z: cos}, float64(turn%5)-2
			from := plus(e.Body.Pos, geom.Vec3{X: -14*sin + side*cos, Y: height, Z: -14*cos - side*sin})
			sure, never := crosses(m.Parts, 0, from, way, 28), !crosses(m.Parts, widestHit, from, way, 28)
			m.pause, m.lastHurt = 0, 0
			b.SetHealth(e, 10)
			arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: from, Way: way, Force: 2, Damage: 1})
			arrow.Set(b.known.noGravity, true)
			hook := &Bobber{owner: p.ID}
			if hook.hits(w, arrow, overlay(way, 28, 0, 28)); sure && !hook.meets || never && hook.meets {
				t.Errorf("turn %d, height %v: a hook meets it: %t", turn, height, hook.meets)
			}
			b.pass(16)
			hurt := m.Health < 10
			if sure && !hurt || never && hurt {
				t.Errorf("turn %d, height %v: hurt %t, crosses a part %t", turn, height, hurt, sure)
			}
			if sure {
				hits++
			} else if never {
				misses++
			}
			if alive(arrow) {
				b.exit(arrow, entity.Discarded)
			}
		}
	}
	if hits < 40 || misses < 40 {
		t.Errorf("%d arrows had to hit and %d to miss, that is no good test", hits, misses)
	}
}

func TestPartsMoveOverArrows(t *testing.T) {
	b := newLab(t, nil)
	r := rand.New(rand.NewPCG(3, 3))
	const shots, ticks, force = 100, 8, 2.0
	missed := 0
	for range shots {
		e, m := b.giant(geom.Vec3{X: 0.5, Y: 90, Z: 0.5})
		target := limbs[r.IntN(len(limbs))]
		sin, cos := math.Sincos(r.Float64() * 2 * math.Pi)
		way, long := geom.Vec3{X: sin, Z: cos}, 0.0
		for i := range ticks {
			long += force * math.Pow(0.99, float64(i))
		}
		meets := geom.Vec3{X: e.Body.Pos.X + (target.Min.X+target.Max.X)/2, Y: e.Body.Pos.Y + (target.Min.Y+target.Max.Y)/2, Z: e.Body.Pos.Z + (target.Min.Z+target.Max.Z)/2 + ticks}
		arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: plus(meets, overlay(way, -long, 0, -long)), Way: way, Force: force, Damage: 1})
		arrow.Set(b.known.noGravity, true)
		for range 2 * ticks {
			b.pass(1)
			b.carry(e, m, geom.Vec3{Z: 1})
		}
		if m.Health == 10 {
			missed++
		}
		b.exit(e, entity.Discarded)
		if alive(arrow) {
			b.exit(arrow, entity.Discarded)
		}
	}
	if missed > 0 {
		t.Errorf("%d of %d arrows missed", missed, shots)
	}
}

func TestDragonsHaveNineIDs(t *testing.T) {
	d := entitytest.New()
	kind := d.ID("minecraft:entity_type", "minecraft:cow")
	d.Entities[kind].Class = "EnderDragon"
	b := newLabWith(t, d, nil)
	e := b.Spawn(b.level, kind, geom.Vec3{Y: 80}, Summoned)
	equal(t, "the next id", b.NewID(), e.ID+9)
	again, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "the next id after loading", b.NewID(), again.ID+9)
	there := b.Move(e, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 80}})
	equal(t, "the next id after a move into another level", b.NewID(), there.ID+9)
	pig := b.Spawn(b.level, b.Types.ID(key.MC("pig")), geom.Vec3{Y: 80}, Summoned)
	equal(t, "the next id after a pig", b.NewID(), pig.ID+1)
	if err := b.Rewrite(pig, b.Save(pig)); err != nil {
		t.Fatal(err)
	}
	equal(t, "the next id after new data for the pig", b.NewID(), pig.ID+2)
}
