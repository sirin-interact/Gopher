package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestNotesCanBeHeard(t *testing.T) {
	s := newScene(t).floor()
	p, at := s.player(), p3(0, 1, 2)
	s.put(at, "note_block")
	s.news.sounds = nil
	p.click(at, geom.North)
	s.run(1)
	if harp := s.b.soundNamed("minecraft:block.note_block.harp"); len(s.news.sounds) != 1 || s.news.sounds[0] != harp {
		t.Errorf("sounds %v, want %d", s.news.sounds, harp)
	}
	s.put(p3(0, 2, 2), "stone")
	s.news.sounds = nil
	p.click(at, geom.North)
	if s.run(1); len(s.news.sounds) != 0 {
		t.Error("a covered note block sounds")
	}
}

func TestTrampledFarmlandLiftsWhoStandsThere(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 2)
	s.put(at, "farmland")
	cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1.9375, Z: 2.5})
	s.b.Land(s.l.Level, at, cow, 5)
	s.expect(at, "dirt")
	if cow.Body.Pos.Y != 2 {
		t.Errorf("the cow stands at %v", cow.Body.Pos.Y)
	}
}

func TestShovelsPutOutCampfires(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 2)
	s.b.data.Items[s.b.data.ID("minecraft:item", "minecraft:iron_axe")].Transformer = "shovel"
	s.put(at, "campfire[lit=true]")
	p := s.player()
	p.hold("iron_axe", 1)
	if s.l.apply(at, &Click{By: p, Side: geom.Up, Stack: p.Held(false)}); s.is(at, block.Lit) {
		t.Error("the campfire burns on")
	}
}
