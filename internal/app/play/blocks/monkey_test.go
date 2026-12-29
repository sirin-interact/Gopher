package blocks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// bush is what the saplings of these tests become.
type bush struct{}

func (bush) Flower(*tick.Level, geom.BlockPos, *rand.Rand) (registry.State, bool) { return 0, false }

func (bush) Knows(feature key.Key) bool { return feature == "minecraft:spruce" }

func (bush) Grow(l *tick.Level, feature key.Key, at geom.BlockPos, _ *rand.Rand) ([]Change, bool) {
	height := int32(3)
	if feature == "minecraft:mega_spruce" || feature == "minecraft:mega_pine" {
		height = 8
	}
	log := l.Blocks.(interface {
		Get(geom.BlockPos) (registry.State, bool)
	})
	if s, _ := log.Get(at); s != block.Air {
		return nil, false
	}
	var list []Change
	for y := range height {
		list = append(list, Change{block.Add(at, 0, y, 0), 1})
	}
	return list, true
}

func TestSaplings(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Flora = bush{} })
	s.random = true
	s.rules["minecraft:random_tick_speed"] = 30
	s.fill(p3(-12, 0, -12), p3(12, 0, 12), "dirt")
	s.put(p3(0, 1, 0), "oak_sapling")
	s.until(200000, "a tree", func() bool { return s.name(p3(0, 1, 0)) == "stone" })
	s.expect(p3(0, 3, 0), "stone")
	p := s.player()
	p.stand(4.5, 1, 3.5, 0, 0)
	for _, at := range []pos{p3(5, 1, 5), p3(6, 1, 5), p3(5, 1, 6), p3(6, 1, 6)} {
		s.put(at, "spruce_sapling")
	}
	p.hold("bone_meal", 64)
	for range 30 {
		p.click(p3(6, 1, 5), geom.Up)
	}
	s.expect(p3(5, 8, 5), "stone")
	s.expect(p3(6, 1, 6), "air")
}

// meddler is a listener that refuses at random and changes the world meanwhile, like a careless plugin.
type meddler struct {
	Quiet
	s    *scene
	r    *rand.Rand
	left int // changes it may still make in this tick
}

func (m *meddler) act() bool {
	if m.left > 0 && m.r.IntN(8) == 0 {
		m.left--
		p := p3(m.r.Int32N(16)-8, m.r.Int32N(10)-2, m.r.Int32N(16)-8)
		m.s.b.Set(m.s.l.Level, p, registry.State(m.r.IntN(len(m.s.data.States))), m.r.IntN(2) == 0)
	}
	return m.r.IntN(10) != 0
}

func (m *meddler) Wants() Frequent                                                 { return Updates | Currents }
func (m *meddler) Updating(Place, geom.BlockPos) bool                              { return m.act() }
func (m *meddler) Powering(_ Place, _ int, now *int)                               { *now = (*now + m.r.IntN(3)) % 20 }
func (m *meddler) Damaging(Player, Place, geom.Face, *bool) bool                   { return m.act() }
func (m *meddler) Breaking(Player, *Break) bool                                    { return m.act() }
func (m *meddler) Placing(Player, Place, registry.State, geom.BlockPos, bool) bool { return m.act() }
func (m *meddler) Using(Player, Place, *Click) (bool, bool)                        { return m.act(), m.act() }
func (m *meddler) Filling(Player, Place, geom.Face, bool, bool) bool               { return m.act() }
func (m *meddler) Becoming(Place, registry.State, Reason, geom.BlockPos) bool      { return m.act() }
func (m *meddler) Flowing(Place, geom.BlockPos, geom.Face) bool                    { return m.act() }
func (m *meddler) Moving(Place, geom.Face, bool, []geom.BlockPos) bool             { return m.act() }
func (m *meddler) Exploding(*Blast) bool                                           { return m.act() }

// Nothing a player, a machine and a plugin do together may break the rules of the package.
func TestRandomPlay(t *testing.T) {
	for seed := range uint64(12) {
		m := &meddler{r: dice(seed)}
		s := newScene(t, func(e *Env) {
			e.Listener, e.Flora, e.Chained = m, bush{}, 2000
			e.Settings = decided(func(set *Settings) { set.Wires.Quick = seed%3 == 1 })
		}).floor()
		m.s, s.random = s, true
		s.rules["minecraft:random_tick_speed"] = 30
		s.sky.rain = seed%2 == 0
		r, p := dice(seed+100), s.player()
		random := func() pos { return p3(r.Int32N(12)-6, r.Int32N(6), r.Int32N(12)-6) }
		for range 300 {
			m.left = 5
			at := random()
			switch r.IntN(8) {
			case 0, 1, 2:
				s.l.set(at, registry.State(r.IntN(len(s.data.States))), notify)
			case 3:
				p.creative = r.IntN(2) == 0
				p.stand(float64(at.X)+0.5, float64(at.Y)+1, float64(at.Z)+0.5, r.Float32()*360, r.Float32()*180-90)
				p.hands[0].Item, p.hands[0].Count = registry.ID(1+r.IntN(len(s.data.Items)-1)), 1+r.Int32N(3)
				s.b.UseOn(p, &in.UseOn{Pos: random(), Face: geom.Face(r.IntN(6)), Cursor: [3]float32{r.Float32(), r.Float32(), r.Float32()}})
				s.b.Use(p, false)
			case 4:
				s.b.Dig(p, &in.Dig{Action: in.DigAction(r.IntN(4)), Pos: random(), Face: geom.Face(r.IntN(6))})
			case 5:
				if d := s.l.storageAt(at); d != nil {
					d.Inventory.Set(r.IntN(d.Inventory.Len()), s.item("stone", r.Int32N(64)))
				}
			case 6:
				if r.IntN(10) == 0 {
					s.b.Explode(s.l.Level, Explosion{At: block.Middle(at), Power: r.Float32() * 5, Fire: r.IntN(2) == 0, Decay: true})
				}
			default:
				e := s.crowd.add([]string{"cow", "arrow", "minecart", "oak_boat"}[r.IntN(4)], block.Middle(at))
				s.b.Inside(s.l.Level, e)
				s.b.Step(s.l.Level, at, e)
				s.b.Land(s.l.Level, at, e, r.Float64()*10)
				s.b.Strike(s.l.Level, at, geom.Face(r.IntN(6)), block.Middle(at), e)
				s.crowd.Remove(s.l.Level, e)
			}
			s.run(1)
		}
		s.b.StopDigging(p)
		s.check()
	}
}

// check looks for traces of broken bookkeeping.
func (s *scene) check() {
	s.t.Helper()
	if q := &s.l.updates; q.count != 0 || len(q.stack)+len(q.fresh) != 0 {
		s.t.Fatal("updates are left in the queue")
	}
	if len(s.b.diggers) != 0 {
		s.t.Fatal("somebody still digs")
	}
	for c := range s.l.world.All() {
		for _, e := range c.Entities {
			if k := s.l.kind(s.l.get(e.Pos)); k.entityType != e.Type {
				s.t.Fatalf("a block entity %d is left at %v in %s", e.Type, e.Pos, s.text(e.Pos))
			}
		}
	}
	ticking := map[pos]bool{}
	for _, t := range s.l.tickers {
		if s.l.entity(t.at) == t.entity && !t.gone {
			if ticking[t.at] {
				s.t.Fatalf("the block entity at %v ticks twice", t.at)
			}
			ticking[t.at] = true
		}
	}
	for c := range s.l.world.All() {
		for _, e := range c.Entities {
			if k := s.l.kind(s.l.get(e.Pos)); k.run != nil && !ticking[e.Pos] {
				s.t.Fatalf("%s at %v does not tick", s.text(e.Pos), e.Pos)
			}
		}
	}
	for _, e := range s.l.bodies {
		if e.Removed != 0 {
			s.t.Fatal("a body that is gone still moves")
		}
	}
}
