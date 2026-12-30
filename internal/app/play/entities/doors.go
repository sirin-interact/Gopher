package entities

import (
	"strings"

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
		m := &t.m.mind
		for i := m.at; i < min(m.at+2, len(m.way)); i++ {
			if p := m.way[i]; t.w.paths.Kind(p) == path.WoodenDoor && between(middle(p), t.b.Pos) < atDoor*atDoor {
				m.door, m.ajar = p, doorOpen
				t.plan(deed{do: swingsDoor, at: middle(p), n: 1})
				return true
			}
		}
		return false
	}, stay: func(t *thought) bool { return t.m.mind.ajar > 0 }, run: func(t *thought) {
		if m := &t.m.mind; m.ajar > 1 || !t.inTheWay(m.door) {
			m.ajar--
		}
	}, end: func(t *thought) {
		t.m.mind.ajar = 0
		t.plan(deed{do: swingsDoor, at: middle(t.m.mind.door)})
	}}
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
