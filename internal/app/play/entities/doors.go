package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	doorOpen = 20 // ticks until a being closes a door behind it
	atDoor   = 1.5

	sourceBlocks uint8 = 4
)

// opensDoors lets a being go through doors of wood and copper. Its costs for them have to be 0.
func opensDoors(rank int8) goal {
	return goal{name: "open_door", rank: rank, each: true, begin: func(t *thought) bool {
		p, ok := t.doorAhead()
		if ok {
			t.m.mind.door, t.m.mind.ajar = p, doorOpen
			t.plan(deed{do: swingsDoor, at: middle(p), n: 1})
		}
		return ok
	}, stay: func(t *thought) bool { return t.m.mind.ajar > 0 }, run: func(t *thought) {
		if m := &t.m.mind; m.ajar > 1 || !t.inTheWay(m.door) {
			m.ajar--
		}
	}, end: func(t *thought) {
		t.m.mind.ajar = 0
		t.plan(deed{do: swingsDoor, at: middle(t.m.mind.door)})
	}}
}

// doorAhead returns the lower half of a closed door that a being stands at on its way.
func (t *thought) doorAhead() (geom.BlockPos, bool) {
	m := &t.m.mind
	for i := m.at; i < min(m.at+2, len(m.way)); i++ {
		if p := m.way[i]; t.w.paths.Kind(p) == path.WoodenDoor && between(middle(p), t.b.Pos) < atDoor*atDoor {
			return p, true
		}
	}
	return geom.BlockPos{}, false
}

// swingsDoor opens a door, or closes it.
func swingsDoor(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	at, want, word := blockAt(d.at), "false", "close"
	if d.n > 0 {
		want, word = "true", "open"
	}
	state, _ := s.roomOf(e).Blocks.Get(at)
	b := s.data.BlockOf(state)
	if !s.setOpen(e, at, want) {
		return
	}
	s.sound(s.Level(e), middle(at), doorSound(b.Key, word), sourceBlocks, 1, s.rand.Float32()*0.1+0.9)
	at.Y++
	if half, _ := b.Value(state, "half"); half == "upper" {
		at.Y -= 2
	}
	s.setOpen(e, at, want)
}

func (s *Entities) setOpen(e *entity.Entity, at geom.BlockPos, want string) bool {
	state, _ := s.roomOf(e).Blocks.Get(at)
	b := s.data.BlockOf(state)
	if now, ok := b.Value(state, "open"); !ok || now == want || !strings.HasSuffix(string(b.Key), "_door") {
		return false
	}
	to, ok := b.With(state, "open", want)
	return ok && s.change(e, at, to)
}

func doorSound(door key.Key, word string) key.Key {
	kind := "wooden_door"
	for _, x := range [...][2]string{
		{"copper", "copper_door"}, {"cherry", "cherry_wood_door"}, {"bamboo", "bamboo_wood_door"}, {"crimson", "nether_wood_door"}, {"warped", "nether_wood_door"},
	} {
		if strings.Contains(string(door), x[0]) {
			kind = x[1]
		}
	}
	return key.Key("minecraft:block." + kind + "." + word)
}

// inTheWay reports whether anybody stands where a door would close.
func (t *thought) inTheWay(p geom.BlockPos) bool {
	busy := false
	t.w.room.ents.Around(entity.Size{Width: 1, Height: 2}.At(middle(p)), func(*entity.Entity) bool {
		busy = true
		return false
	})
	return busy
}

const (
	doorOdds   = 10  // one of so many doors that a raider opens is also hit
	doorBreaks = 240 // ticks of blows until a door gives way
	doorStages = 10
	doorKnock  = 20 // one of so many ticks with the sound of a blow
	doorSeen   = 32 // blocks from which its cracks are seen
)

// batters lets a being hit some of the closed doors in its way until they break. It stops as soon as somebody opens the door.
func batters(rank int8, may func(*thought) bool) goal {
	stage := func(t *thought) int32 { return t.m.mind.battered * doorStages / doorBreaks }
	shows := func(t *thought, stage int32) {
		t.plan(deed{do: cracksDoor, at: middle(t.m.mind.wreck), n: float32(stage)})
	}
	return goal{name: "break_door", rank: rank, each: true, begin: func(t *thought) bool {
		p, ok := t.doorAhead()
		if !ok || !may(t) || !t.w.room.breaksDoors(t.w.s.Types.Info(t.e.Type), 1<<normal|1<<hard) || !t.w.s.rule(t.w.room.Level, "minecraft:mob_griefing") || t.m.mind.dice.below(doorOdds) != 0 {
			return false
		}
		p.Y++
		t.m.mind.wreck, t.m.mind.battered = p, 0
		shows(t, 0)
		return true
	}, stay: func(t *thought) bool {
		p := t.m.mind.wreck
		p.Y--
		return t.m.mind.battered < doorBreaks && t.w.paths.Kind(p) == path.WoodenDoor && between(middle(p), t.b.Pos) < 4*atDoor*atDoor
	}, run: func(t *thought) {
		m := &t.m.mind
		if m.dice.below(doorKnock) == 0 {
			t.plan(deed{do: knocksOnDoor, at: middle(m.wreck)})
		}
		was := stage(t)
		if m.battered++; m.battered == doorBreaks {
			t.plan(deed{do: breaksDoor, at: middle(m.wreck)})
		} else if stage(t) != was {
			shows(t, stage(t))
		}
	}, end: func(t *thought) { shows(t, -1) }}
}

func cracksDoor(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.env.Audience.Near(s.Level(e), d.at, doorSeen, nil, &out.BreakProgress{Entity: int32(e.ID), Pos: blockAt(d.at), Stage: int8(d.n)})
}

func knocksOnDoor(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.happen(s.Level(e), blockAt(d.at), "SOUND_ZOMBIE_WOODEN_DOOR", 0)
}

// breaksDoor takes away both halves of a door.
func breaksDoor(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r, at := s.roomOf(e), blockAt(d.at)
	low := at
	low.Y--
	was, _ := r.Blocks.Get(low)
	if !s.change(e, at, 0) {
		return
	}
	if left, _ := r.Blocks.Get(low); s.data.States[left].Block == s.data.States[was].Block {
		s.change(e, low, 0)
	}
	s.happen(r.Level, at, "SOUND_ZOMBIE_DOOR_CRASH", 0)
	s.happen(r.Level, at, "PARTICLES_AND_SOUND_DESTROY_BLOCK", 0)
	s.happen(r.Level, low, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(was))
}
