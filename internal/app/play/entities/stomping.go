package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The official server was watched for all of these.
const (
	stompSide    = 23 // blocks
	stompUp      = 3  // above and below the block it stands on
	stompPause   = 200
	stompAgain   = 20 // ticks until it looks for the next ones
	stompRetry   = 40
	stompGivesUp = 1200 // ticks on the way to them
	stompNear    = 0.41 // blocks from the middle
	stompLasts   = 60
	stompHop     = 0.3
	stompSound   = 6 // ticks between two
	stompPuffs   = 20
)

var stompers = [...]string{"Zombie", "Husk", "Drowned", "ZombieVillager", "ZombifiedPiglin", "Frostbite"}

// stompsEggs makes zombies of all kinds jump on the eggs of turtles until they break. Once they have begun, the rule does not stop them.
func stompsEggs(rank int8, eggs *[]registry.State) goal {
	open := func(t *thought, p geom.BlockPos) bool {
		for range 2 {
			p.Y++
			if state, ok := t.w.room.Blocks.Get(p); !ok || t.w.s.data.States[state].Flags&registry.Air == 0 {
				return false
			}
		}
		return true
	}
	return goal{name: "zombie_attack_turtle_egg", rank: rank, uses: walks | jumps, each: true, begin: func(t *thought) bool {
		m := &t.m.mind
		if t.e.Age < m.stomps.next || t.w.room.set.EggsLast || !t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") {
			return false
		}
		at, ok := t.seekFrom(beside(blockAt(t.b.Pos), geom.Down), stompSide, stompUp, *eggs, func(p geom.BlockPos) bool { return open(t, p) })
		m.stomps = stomping{at: at}
		if m.retry = 0; !ok {
			m.stomps.next = t.e.Age + stompPause + int32((uint32(t.e.ID)*37+uint32(t.e.Age)*11)%stompPause) // others look at other times
		}
		return ok
	}, stay: func(t *thought) bool {
		x := &t.m.mind.stomps
		state, _ := t.w.room.Blocks.Get(x.at)
		return x.seeks < stompGivesUp && isOne(*eggs, state) && open(t, x.at)
	}, run: func(t *thought) {
		m, b := &t.m.mind, t.b
		to, x := middle(m.stomps.at), &m.stomps
		if math.Hypot(b.Pos.X-to.X, b.Pos.Z-to.Z) > stompNear || blockAt(b.Pos).Y != x.at.Y {
			x.seeks++
			if m.retry--; m.retry <= 0 && !t.walking() && t.mayLook() {
				m.retry = stompRetry
				t.walk(to, 1, 0)
			}
			return
		}
		t.halt()
		if x.ticks > 0 {
			b.Vel.Y, t.m.Fallen = stompHop*float64(x.ticks%2*2-1), 0
		}
		t.plan(deed{do: stomps, at: to, n: float32(x.ticks)})
		x.ticks++
	}, end: func(t *thought) {
		t.m.mind.stomps.next = t.e.Age + stompAgain
		t.halt()
	}}
}

// stomping is what a being knows of eggs.
type stomping struct {
	at    geom.BlockPos
	seeks int32 // ticks on the way
	ticks int32 // on them
	next  int32 // age at which it looks for some
}

// hushed reports whether a silent being is quiet with eggs, too. Before 26.4 it is not.
func (s *Entities) hushed(e *entity.Entity) bool {
	silent, _ := e.Meta[s.known.silent].(bool)
	return silent && s.has("minecraft:frostbite")
}

func stomps(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	l, ticks, silent := s.Level(e), int32(d.n), s.hushed(e)
	ear := geom.Vec3{X: d.at.X, Y: d.at.Y + 0.5, Z: d.at.Z}
	if ticks%stompSound == 0 && !silent {
		s.sound(l, ear, "minecraft:entity.zombie.destroy_egg", sourceHostile, 0.5, 0.9+s.rand.Float32()*0.2)
	}
	if ticks > 0 {
		spread := func() float32 { return (s.rand.Float32() - 0.5) * 0.08 }
		s.env.Audience.Near(l, d.at, particleReach, nil, &out.Particles{
			Type: s.data.ID(particleTypes, "minecraft:item"), Options: s.one("minecraft:egg"), At: geom.Vec3{X: d.at.X, Y: d.at.Y + 0.7, Z: d.at.Z},
			Spread: [3]float32{spread(), spread(), spread()}, Speed: 0.15, Count: 3,
		})
	}
	if ticks <= stompLasts {
		return
	}
	r, at := s.roomOf(e), blockAt(d.at)
	if !s.env.Listener.Trampling(e, at) || !s.still(r, e, m) || !s.change(e, at, s.plainState("minecraft:air")) {
		m.mind.stomps.ticks = 0 // somebody objects, so it starts all over
		return
	}
	if !silent {
		s.sound(l, ear, "minecraft:entity.turtle.egg_break", sourceBlocks, 0.7, 0.9+s.rand.Float32()*0.2)
	}
	spread := func() float32 { return float32(s.rand.NormFloat64() * 0.02) }
	for range stompPuffs {
		s.env.Audience.Near(l, d.at, particleReach, nil, &out.Particles{
			Type: s.data.ID(particleTypes, "minecraft:poof"), At: d.at, Spread: [3]float32{spread(), spread(), spread()}, Speed: 0.15, Count: 1,
		})
	}
}
