package entities

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	snowGolemOdds   = 10 // one of so many tries to find a monster
	snowGolemPace   = 1.25
	snowGolemReach  = 10 // blocks up to which it comes close
	snowGolemPause  = 20 // ticks between two snowballs
	snowGolemForce  = 1.6
	snowGolemSpread = 12
	snowGolemAim    = 1.1 // blocks below the eyes of its target
	snowGolemLob    = 0.2 // blocks higher for each block of distance
	snowGolemHeat   = 1   // damage per tick
	snowGolemWet    = 1
	snowGolemFeet   = 0.25 // blocks from its middle where it leaves snow
	snowGolemRest   = 20   // ticks between two looks at the ground while it stands
	snowGolemHead   = 16   // bit of its flags

	snowGolemMelts = "minecraft:gameplay/snow_golem_melts"
	snowGolemTable = "minecraft:shearing/snow_golem"
)

// SnowGolem is what only snow golems have.
type SnowGolem struct {
	Pumpkin bool

	land *snowGolemLand
}

// snowGolemLand is what a version says about the places where snow golems are.
type snowGolemLand struct {
	biomes, dimensions []int8 // 1 where they melt, -1 where not, 0 when nothing is said
	carries            []bool // by state, whether snow can lie on it
	snow               registry.State
}

func snowGolem(prey *[]registry.ID, land *snowGolemLand) *species {
	return &species{
		goals: []goal{snowGolemThrows(1), heels(4, 1), stroll(5, 1), watches(6, 6), glances(7)},
		hunts: []goal{huntsAny(1, snowGolemOdds, prey, nil)},
		costs: path.Plain, voice: "snow_golem", loud: 1, act: snowGolemActs,
		nature: func() nature { return &SnowGolem{Pumpkin: true, land: land} },
		hooks:  hooks{shears: snowGolemShorn},
	}
}

func (x *SnowGolem) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	on, known := c.Bool("Pumpkin")
	x.Pumpkin = on || !known
}

func (x *SnowGolem) save(_ *Entities, c *nbt.Compound) { c.PutBool("Pumpkin", x.Pumpkin) }

func (x *SnowGolem) show(s *Entities, e *entity.Entity) {
	bits := int8(0)
	if x.Pumpkin {
		bits = snowGolemHead
	}
	s.mark(e, "SnowGolem", "DATA_PUMPKIN_ID", bits)
}

func (g *snowGolemLand) read(s *Entities) {
	g.biomes, g.dimensions = s.snowGolemHeat(biomes, "worldgen/biome"), s.snowGolemHeat("minecraft:dimension_type", "dimension_type")
	if id := s.data.ID(blocks, "minecraft:snow"); id != registry.None {
		g.snow = s.data.Blocks[id].Default
	}
	tagged := func(b registry.ID, names ...key.Key) bool {
		for _, name := range names {
			if s.data.Tagged(blocks, name, b) {
				return true
			}
		}
		return false
	}
	g.carries = make([]bool, len(s.data.States))
	for i := range s.data.States {
		x, b := &s.data.States[i], s.data.BlockOf(registry.State(i))
		layers, _ := b.Value(registry.State(i), "layers")
		full := x.Sturdy>>(3*uint(geom.Up))&1 != 0 || b.Class == "SnowLayerBlock" && layers == "8"
		g.carries[i] = tagged(x.Block, "minecraft:support_override_snow_layer", "minecraft:snow_layer_can_survive_on") ||
			full && !tagged(x.Block, "minecraft:cannot_support_snow_layer", "minecraft:snow_layer_cannot_survive_on")
	}
}

// snowGolemHeat reads for each entry of a registry whether snow golems melt there.
func (s *Entities) snowGolemHeat(name key.Key, folder string) []int8 {
	r := s.data.Reg[name]
	if r == nil || s.data.Files == nil {
		return nil
	}
	heat := make([]int8, len(r.Keys))
	for i, k := range r.Keys {
		space, file, _ := strings.Cut(string(k), ":")
		b, _ := s.data.File("data/" + space + "/" + folder + "/" + file + ".json")
		var about struct{ Attributes map[string]json.RawMessage }
		var on bool
		if json.Unmarshal(b, &about) != nil || json.Unmarshal(about.Attributes[snowGolemMelts], &on) != nil {
			continue
		}
		if heat[i] = -1; on {
			heat[i] = 1
		}
	}
	return heat
}

func (g *snowGolemLand) hot(r *room, at geom.BlockPos) bool {
	said := func(heat []int8, id registry.ID) int8 {
		if id < 0 || int(id) >= len(heat) {
			return 0
		}
		return heat[id]
	}
	if v := said(g.biomes, r.Biome(at)); v != 0 {
		return v > 0
	}
	return said(g.dimensions, r.Dim.Type) > 0
}

func snowGolemActs(t *thought) {
	g, at := t.m.Nature.(*SnowGolem).land, blockAt(t.b.Pos)
	if g.hot(t.w.room, at) {
		t.hurt(onFire, snowGolemHeat)
	}
	if t.m.fluids.Water > 0 || t.w.s.rained(t.w.room, at) {
		t.hurt(drowning, snowGolemWet)
	}
	if t.m.rest.now && (t.e.Age+int32(t.e.ID))%snowGolemRest != 0 {
		return
	}
	from, to := blockAt(plus(t.b.Pos, geom.Vec3{X: -snowGolemFeet, Z: -snowGolemFeet})), blockAt(plus(t.b.Pos, geom.Vec3{X: snowGolemFeet, Z: snowGolemFeet}))
	for x := from.X; x <= to.X; x++ {
		for z := from.Z; z <= to.Z; z++ {
			if p := (geom.BlockPos{X: x, Y: at.Y, Z: z}); g.lies(t.w.s, t.w.room, p) && t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") {
				t.plan(deed{do: snowGolemSnows, at: middle(p)})
			}
		}
	}
}

// lies reports whether there is room for snow at a place.
func (g *snowGolemLand) lies(s *Entities, r *room, p geom.BlockPos) bool {
	here, ok := r.Blocks.Get(p)
	p.Y--
	below, _ := r.Blocks.Get(p)
	return ok && g.snow != 0 && s.data.States[here].Flags&registry.Air != 0 && g.carries[below]
}

func snowGolemSnows(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	g, r, p := m.Nature.(*SnowGolem).land, s.roomOf(e), blockAt(d.at)
	if g.lies(s, r, p) {
		s.change(e, p, g.snow)
	}
}

// snowGolemThrows makes a snow golem throw snowballs at its target, from farther away when it cannot get closer.
func snowGolemThrows(rank int8) goal {
	hunting := func(t *thought) bool { return t.prey() != nil }
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		t.m.mind.retry, t.m.mind.failed = 0, 0
		return hunting(t)
	}, stay: hunting, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		seen, near := t.sees(o), between(o.Body.Pos, t.b.Pos) <= snowGolemReach*snowGolemReach
		if seen && near {
			t.halt()
		} else if !t.odd() {
			t.chase(o, snowGolemPace, 0)
		}
		t.lookAtEntity(o, 30)
		if stuck := m.failed > 0 && !t.walking(); m.rest == 0 && seen && (near || stuck) {
			m.rest = snowGolemPause
			t.plan(deed{do: snowGolemShoots, other: o.ID})
		}
	}, end: halts}
}

func snowGolemShoots(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := e.Body.Pos
	at.Y += float64(s.eye(e)) - mouthGap
	way := geom.Vec3{X: o.Body.Pos.X - at.X, Y: o.Body.Pos.Y + float64(s.eye(o)) - snowGolemAim - at.Y, Z: o.Body.Pos.Z - at.Z}
	way.Y += math.Hypot(way.X, way.Z) * snowGolemLob
	if s.Shoot(s.Level(e), Shot{Kind: s.Types.ID("minecraft:snowball"), By: e, At: at, Way: way, Force: snowGolemForce, Spread: snowGolemSpread}) != nil {
		s.play(e, "minecraft:entity.snow_golem.shoot", 1, 0.4/(s.rand.Float32()*0.4+0.8), true)
	}
}

// snowGolemShorn takes the pumpkin off a snow golem.
func snowGolemShorn(s *Entities, e *entity.Entity, m *Mob, by *Shears) bool {
	x, r := m.Nature.(*SnowGolem), s.roomOf(e)
	if !x.Pumpkin {
		return false
	}
	by.Drops = s.roll(e, snowGolemTable, Occasion{Tool: by.Tool})
	if !s.env.Listener.Shearing(e, by) || !s.still(r, e, m) || !x.Pumpkin {
		return false
	}
	x.Pumpkin = false
	x.show(s, e)
	s.play(e, "minecraft:entity.snow_golem.shear", 1, 1, true)
	s.golemDrops(r.Level, e, by.Drops...)
	return true
}

// golemDrops lets items fall out of a golem, which may be gone already.
func (s *Entities) golemDrops(l *tick.Level, e *entity.Entity, list ...item.Stack) {
	at := s.mouth(e)
	for _, st := range list {
		s.shed(e, l, at, s.scattered(), st)
	}
}

// snowballPushes pushes a player that a snowball hits, although it does no harm.
func snowballPushes(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	if !alive(victim) || !isPlayer(victim) {
		return
	}
	l, src := LivingOf(victim), Source{Type: s.Damage(thrown).Type, By: s.shooterOf(e, x), Direct: e}
	if !l.Dead() && l.pause <= l.MostPause()/2 && !s.spared(victim, l, &src, s.hurtOf(src.Type)) {
		s.Knock(victim, l, src.By, ShovedByHit, hitPush, e.Body.Pos.X-victim.Body.Pos.X, e.Body.Pos.Z-victim.Body.Pos.Z)
	}
}
