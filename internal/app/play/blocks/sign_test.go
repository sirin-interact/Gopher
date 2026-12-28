package blocks

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (s *scene) sign(p pos, side string) (lines []any, color string, glows bool) {
	c, _ := s.b.Saved(s.l.Level, p).Compound(side)
	list, _ := c.List("messages")
	color, _ = c.String("color")
	glows, _ = c.Bool("has_glowing_text")
	return list.Items, color, glows
}

func TestSign(t *testing.T) {
	s := newScene(t).floor()
	p, thief := s.player(), s.player()
	p.stand(0.5, 1, 0.5, south, 50)
	p.hold("oak_sign", 1)
	at := p3(0, 1, 2)
	p.click(p3(0, 0, 2), geom.Up)
	if len(p.windows) != 1 || p.windows[0].Kind != SignText || !p.windows[0].Front {
		t.Fatalf("windows %+v", p.windows)
	}
	s.b.Write(thief, &in.SignText{Pos: at, Front: true, Lines: [4]string{"mine"}})
	s.b.Write(p, &in.SignText{Pos: at, Front: true, Lines: [4]string{"Farm", "", "keep out"}})
	if lines, _, _ := s.sign(at, "front_text"); len(lines) != 4 || lines[0] != "Farm" || lines[2] != "keep out" {
		t.Errorf("the sign says %v", lines)
	}
	s.b.Write(p, &in.SignText{Pos: at, Front: true, Lines: [4]string{"again"}})
	if lines, _, _ := s.sign(at, "front_text"); lines[0] != "Farm" {
		t.Error("a player writes without the window")
	}
	p.hold("red_dye", 2)
	p.click(at, geom.North)
	if p.click(at, geom.North); len(p.windows) != 2 {
		t.Error("the same color again does not open the sign")
	}
	if _, color, _ := s.sign(at, "front_text"); color != "red" || p.holds() != "1 red_dye" {
		t.Errorf("the text is %s, the hand holds %s", color, p.holds())
	}
	p.stand(0.5, 1, 4.5, north, 30)
	p.hold("glow_ink_sac", 1)
	p.click(at, geom.South)
	if _, _, glows := s.sign(at, "back_text"); !glows {
		t.Error("the back does not glow")
	}
	p.click(at, geom.South)
	if n := len(p.windows); n != 3 || p.windows[2].Front {
		t.Errorf("%d windows", n)
	}
	s.b.Write(p, &in.SignText{Pos: at, Lines: [4]string{"back"}})
	if lines, _, glows := s.sign(at, "back_text"); lines[0] != "back" || !glows {
		t.Errorf("the back says %v", lines)
	}
	p.hold("honeycomb", 1)
	p.click(at, geom.South)
	p.click(at, geom.South)
	if len(p.windows) != 3 {
		t.Error("a waxed sign opens")
	}
	saved := s.b.Saved(s.l.Level, at)
	other := newScene(t).floor()
	other.raw(at, "oak_sign")
	c := other.l.world.Column(at.Chunk())
	c.PutEntity(entityOf(other, at, saved))
	other.b.Attach(other.l.Level, c)
	if !nbt.Equal(saved, other.b.Saved(other.l.Level, at)) {
		t.Error("the sign changes when it is loaded")
	}
}

func TestPortalsAreFoundAndBuilt(t *testing.T) {
	s := newScene(t).floor()
	if _, ok := s.b.FindPortal(s.l.Level, p3(0, 1, 0), 128); ok {
		t.Error("a portal where there is none")
	}
	first, ok := s.b.MakePortal(s.l.Level, p3(0, 1, 0), 0)
	if !ok || first.Y != 1 {
		t.Fatalf("portal at %v", first)
	}
	s.expect(p3(first.X, first.Y+2, first.Z), "nether_portal[axis=x]")
	s.expect(p3(first.X-1, first.Y, first.Z), "obsidian")
	if at, ok := s.b.FindPortal(s.l.Level, p3(10, 9, 10), 128); !ok || at != first && at != p3(first.X+1, first.Y, first.Z) {
		t.Errorf("found %v, want %v", at, first)
	}
	if _, ok := s.b.FindPortal(s.l.Level, p3(40, 9, 40), 16); ok {
		t.Error("found a portal that is too far")
	}
	if _, ok := s.b.FindPortal(s.l.Level, p3(40, 9, 40), math.MaxInt32); !ok {
		t.Error("no portal in the whole world")
	}
	// It stays whole when a neighbour changes, and entities notice it.
	s.put(p3(first.X, first.Y, first.Z+1), "stone")
	s.expect(first, "nether_portal")
	s.b.Inside(s.l.Level, s.crowd.add("cow", geom.Vec3{X: float64(first.X) + 0.5, Y: float64(first.Y), Z: float64(first.Z) + 0.5}))
	if s.crowd.portals == 0 {
		t.Error("nobody noticed the portal")
	}
	void := newScene(t)
	if at, ok := void.b.MakePortal(void.l.Level, p3(5, 20, 5), 2); !ok || at.Y != 70 {
		t.Errorf("a portal in the void at %v", at)
	} else {
		void.expect(at, "nether_portal[axis=z]")
		void.expect(p3(at.X+1, at.Y-1, at.Z), "obsidian")
	}
}

// Commands put blocks where they could not stand, and portals into a frame one block after the other.
func TestCommandsPlaceWhatCannotStand(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(9, 5, 9), "torch")
	s.expect(p3(9, 5, 9), "torch")
	for x := int32(0); x < 4; x++ {
		for y := int32(1); y < 6; y++ {
			if x == 0 || x == 3 || y == 1 || y == 5 {
				s.put(p3(x, y, 0), "obsidian")
			}
		}
	}
	for x := int32(1); x < 3; x++ {
		for y := int32(2); y < 5; y++ {
			s.put(p3(x, y, 0), "nether_portal[axis=x]")
		}
	}
	for x := int32(1); x < 3; x++ {
		for y := int32(2); y < 5; y++ {
			s.expect(p3(x, y, 0), "nether_portal[axis=x]")
		}
	}
	s.put(p3(1, 5, 0), "air")
	s.expect(p3(2, 2, 0), "air")
}

// The nether has empty space above its ceiling, where nobody comes back from.
func TestPortalsStayBelowTheCeiling(t *testing.T) {
	s := sceneOf(t, usualVersion(t), "minecraft:the_nether")
	const ceiling = 47
	for x := int32(-20); x <= 20; x++ {
		for z := int32(-20); z <= 20; z++ {
			s.raw(p3(x, ceiling, z), "stone")
		}
	}
	at, ok := s.b.MakePortal(s.l.Level, p3(0, ceiling-1, 0), 0)
	if !ok || at.Y+3 >= ceiling {
		t.Fatalf("portal at %v", at)
	}
	s.expect(at, "nether_portal[axis=x]")
	s.expect(p3(at.X, ceiling, at.Z), "stone")
}

// Whoever comes later gets the whole chunk, which is made anew only after its revision changed.
func TestNewTextOfSignsReachesNewPlayers(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	p.hold("oak_sign", 1)
	p.click(p3(0, 0, 2), geom.Up)
	c := s.l.world.Column(at.Chunk())
	before := c.Rev
	s.b.Write(p, &in.SignText{Pos: at, Front: true, Lines: [4]string{"Farm"}})
	if c.Rev == before {
		t.Error("the revision of the chunk is the old one")
	}
}
