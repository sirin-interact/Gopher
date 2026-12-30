package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	batShy     = 4.0 // blocks to a player from which on it does not hang any longer
	batLight   = 3   // brightest place where it appears
	batSqueaks = 4   // one of so many calls is heard while it hangs
	batPitch   = 0.95
	batFlag    = 1

	batTurns    = 200 // one of so many ticks it turns its head while it hangs
	batRoosts   = 100 // one of so many ticks it hangs up below a block
	batWanders  = 30  // one of so many ticks it flies elsewhere
	batNear     = 2.0 // blocks
	batSide     = 6
	batDown     = 2
	batUp       = 3
	batSpeed    = 0.5 // blocks per tick
	batLift     = 0.7
	batEager    = 0.1 // share of the way to its new speed in a tick
	batHover    = 0.6 // share of its speed up or down that it keeps
	batSaved    = "BatFlags"
	batSpawners = "minecraft:bats_spawnable_on"
)

// Bat is what only bats have.
type Bat struct {
	Hangs bool

	flies bool // to a place
	to    geom.BlockPos
}

func batKind() *species {
	return &species{
		costs: path.Airy, voice: "bat", loud: 0.1, calls: 80, act: batActs,
		nature: func() nature { return &Bat{} },
		hooks: hooks{
			roams: flies, drifts: true, moves: batMoves, spawns: batAppears, sound: batSounds, wounded: batStirs, eludes: true,
		},
	}
}

func flaps(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(*Bat)
	return ok && !x.Hangs
}

func (x *Bat) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Hangs = number(c, batSaved, 0)&batFlag != 0
}

func (x *Bat) save(_ *Entities, c *nbt.Compound) {
	note(c, batSaved, int8(number(c, batSaved, 0)&^batFlag)|switched(x.Hangs), !x.Hangs)
}

func (x *Bat) show(s *Entities, e *entity.Entity) {
	e.SetFlag(s.Types.Of(e.Type, "Bat", "DATA_ID_FLAGS"), batFlag, x.Hangs)
}

// batAppears wants the stone of dark caves.
func batAppears(w *worker, d dice, at geom.BlockPos) bool {
	return w.stands(at, batSpawners) && !w.room.Open(at) && int32(w.room.brightness(at)) <= d.below(batLight+1)
}

func batSounds(m *Mob, sound string) (key.Key, float32, float32) {
	if sound == "ambient" && m.Nature.(*Bat).Hangs && m.mind.dice.below(batSqueaks) != 0 {
		return "", 0, 0
	}
	return key.Key("minecraft:entity.bat." + sound), m.kind.loud, batPitch
}

func batActs(t *thought) {
	x, d, here := t.m.Nature.(*Bat), &t.m.mind.dice, blockAt(t.b.Pos)
	above, _ := t.w.room.Blocks.Get(geom.BlockPos{X: here.X, Y: here.Y + 1, Z: here.Z})
	roof := t.w.s.data.States[above].Flags&registry.Conducts != 0
	if x.Hangs {
		if _, far := t.nearest(); !roof || far < batShy*batShy {
			x.Hangs = false
			t.plan(deed{do: batLeaves})
			return
		}
		if d.below(batTurns) == 0 {
			sin, cos := math.Sincos(2 * math.Pi * d.share())
			t.m.mind.glance = geom.Vec3{X: cos, Z: sin}
		}
		at := plus(t.b.Pos, t.m.mind.glance)
		at.Y += float64(t.m.eyes)
		t.lookAt(at, headTurn)
		return
	}
	if d.below(batRoosts) == 0 && roof {
		x.Hangs, x.flies = true, false
		t.plan(deed{do: batSettles})
		return
	}
	if x.flies = x.flies && t.skyOpen(x.to); !x.flies || d.below(batWanders) == 0 || between(middle(x.to), t.b.Pos) < batNear*batNear {
		x.flies, x.to = true, geom.BlockPos{X: here.X + d.spread(batSide), Y: here.Y - batDown + d.below(batDown+batUp+1), Z: here.Z + d.spread(batSide)}
	}
	to, v := middle(x.to), &t.b.Vel
	way := geom.Vec3{X: to.X - t.b.Pos.X, Y: to.Y - t.b.Pos.Y, Z: to.Z - t.b.Pos.Z}
	if far := math.Hypot(way.X, way.Z); far > boxMargin {
		v.X += (way.X/far*batSpeed - v.X) * batEager
		v.Z += (way.Z/far*batSpeed - v.Z) * batEager
	}
	v.Y += (math.Copysign(batLift, way.Y) - v.Y) * batEager
	t.b.Rot.Yaw = turned(geom.Rot{Yaw: yawTo(*v)}).Yaw
}

// batMoves keeps the head of one that hangs at the block above.
func batMoves(t *thought, _ gait) bool {
	b := t.b
	if t.m.Fallen = 0; t.m.Nature.(*Bat).Hangs {
		b.Vel, b.OnGround = geom.Vec3{}, false
		b.Pos.Y = math.Floor(b.Pos.Y) + 1 - float64(b.Size.Height)
		return true
	}
	b.Vel.Y *= batHover
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &t.m.Living), Drag: float32(airDrag), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	if t.m.fluids.Water > 0 {
		b.Vel.X, b.Vel.Z = b.Vel.X*swimDrag, b.Vel.Z*swimDrag
	}
	return true
}

// batMay asks about what a bat has just begun, and undoes it when somebody objects.
func (s *Entities) batMay(e *entity.Entity, m *Mob, hangs bool) bool {
	if r := s.roomOf(e); s.env.Listener.Roosting(e, hangs) {
		return s.still(r, e, m)
	}
	m.Nature.(*Bat).Hangs = !hangs
	return false
}

func batSettles(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if s.batMay(e, m, true) {
		m.Nature.show(s, e)
	}
}

func batLeaves(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if !s.batMay(e, m, false) {
		return
	}
	m.Nature.show(s, e)
	s.happen(s.Level(e), blockAt(e.Body.Pos), "SOUND_BAT_LIFTOFF", 0)
}

// batStirs lets one that is hurt fly off.
func batStirs(s *Entities, e *entity.Entity, m *Mob, _ *Hit) {
	if x := m.Nature.(*Bat); x.Hangs && s.batMay(e, m, false) {
		x.Hangs = false
		x.show(s, e)
	}
}
