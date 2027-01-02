package blocks

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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
	if p.click(at, geom.South); len(p.windows) != 3 || p.holds() != "1 glow_ink_sac" {
		t.Errorf("ink on an empty side: %d windows, the hand holds %s", len(p.windows), p.holds())
	}
	s.b.Write(p, &in.SignText{Pos: at, Lines: [4]string{"behind"}})
	p.click(at, geom.South)
	if _, _, glows := s.sign(at, "back_text"); !glows {
		t.Error("the back does not glow")
	}
	p.click(at, geom.South)
	if n := len(p.windows); n != 4 || p.windows[3].Front {
		t.Errorf("%d windows", n)
	}
	s.b.Write(p, &in.SignText{Pos: at, Lines: [4]string{"back"}})
	if lines, _, glows := s.sign(at, "back_text"); lines[0] != "back" || !glows {
		t.Errorf("the back says %v", lines)
	}
	p.hold("honeycomb", 1)
	p.click(at, geom.South)
	p.click(at, geom.South)
	if len(p.windows) != 4 {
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

func TestSignsTakeOnlyWhatOneCanType(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(0.5, 1, 0.5, south, 50)
	p.hold("oak_sign", 1)
	p.click(p3(0, 0, 2), geom.Up)
	s.b.Write(p, &in.SignText{Pos: p3(0, 1, 2), Front: true, Lines: [4]string{"§k§csecret", "a\nb\x00", "50§ 값", "§§4x§"}})
	want := []any{"secret", "ab", "50 값", "x"}
	if lines, _, _ := s.sign(p3(0, 1, 2), "front_text"); !slices.Equal(lines, want) {
		t.Errorf("the sign says %q, want %q", lines, want)
	}
}

// TestNoAnswersFromOutsideOfTheWorld clicks below the lowest block, where clients keep nothing.
func TestNoAnswersFromOutsideOfTheWorld(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	lowest := s.l.Dim.MinY
	p.stand(0.5, float64(lowest), 0.5, south, 50)
	for _, at := range []pos{p3(0, lowest, 0), p3(0, lowest-1, 0)} {
		s.b.UseOn(p, &in.UseOn{Pos: at, Face: geom.Down, Cursor: [3]float32{0.5, 0, 0.5}})
		s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: at})
	}
	for _, m := range p.seen {
		if c, ok := m.(*out.BlockChange); ok && c.Pos.Y < lowest {
			t.Errorf("the client hears of %v", c.Pos)
		}
	}
}

func TestPortalsAreFoundAndBuilt(t *testing.T) {
	s := newScene(t).floor()
	if _, ok := s.b.FindPortal(s.l.Level, p3(0, 1, 0), 128); ok {
		t.Error("a portal where there is none")
	}
	first, ok := s.b.MakePortal(s.l.Level, p3(0, 1, 0), 0, 16, nil)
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
	s.b.Inside(s.l.Level, s.crowd.add("cow", first.Foot()))
	if s.crowd.portals == 0 {
		t.Error("nobody noticed the portal")
	}
	void := newScene(t)
	if at, ok := void.b.MakePortal(void.l.Level, p3(5, 20, 5), 2, 16, nil); !ok || at.Y != 70 {
		t.Errorf("a portal in the void at %v", at)
	} else {
		void.expect(at, "nether_portal[axis=z]")
		void.expect(p3(at.X+1, at.Y-1, at.Z), "obsidian")
	}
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

func TestPortalsStayBelowTheRoof(t *testing.T) {
	for _, c := range []struct{ floor, from, want int32 }{{0, 18, 1}, {-1, 100, 10}} {
		s := newScene(t)
		s.l.Dim.Logical = 20 - s.l.Dim.MinY
		s.fill(p3(-40, 20, -40), p3(40, 20, 40), "stone")
		if c.floor >= 0 {
			s.fill(p3(-40, c.floor, -40), p3(40, c.floor, 40), "stone")
		}
		if at, ok := s.b.MakePortal(s.l.Level, p3(0, c.from, 0), 0, 16, nil); !ok || at.Y != c.want {
			t.Errorf("from %d with ground at %d: portal at %v", c.from, c.floor, at)
		}
	}
}

func TestWaxOnSignsIsSeenAndHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at, p := p3(0, 1, 2), s.player()
		s.put(at, "oak_sign")
		p.hold("honeycomb", 2)
		*s.news = news{}
		p.click(at, geom.North)
		loud, sounds := d.LevelEvents["PARTICLES_AND_SOUND_WAX_ON"], 0
		if loud.Number == 0 {
			loud, sounds = d.LevelEvents["PARTICLES_WAX_ON"], 1
		}
		if len(s.news.happens) != 1 || s.news.happens[0].Code != loud || len(s.news.sounds) != sounds || sounds > 0 && s.news.sounds[0] != s.b.sounds.Wax {
			t.Errorf("shown %+v, heard %v", s.news.happens, s.news.sounds)
		}
		if left := p.Held(false).Count; left != 1 {
			t.Errorf("%d are left", left)
		}
	})
}

func TestSignsHaveFourLines(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "oak_sign")
	for text, want := range map[string]string{`["a","b"]`: `["","","",""]`, `["a","b","c","d"]`: `["a","b","c","d"]`, `["a","b","c","d","e"]`: `["","","",""]`} {
		lines, _ := nbt.Parse(text)
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("front_text", nbt.NewCompound().Put("messages", lines)))
		side, _ := s.b.Saved(s.l.Level, at).Compound("front_text")
		if got, _ := side.List("messages"); nbt.Format(got) != want {
			t.Errorf("%s is %s", text, nbt.Format(got))
		}
	}
}

// Measured in all versions: x and z count from the middle of the sign.
func TestSidesOfSigns(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		at := p3(7, 1, -3)
		for _, c := range []struct {
			sign  string
			x, z  float64
			front bool
		}{
			{"oak_sign[rotation=0]", 1.5, 0, true}, {"oak_sign[rotation=0]", -1.5, 0, true}, {"oak_sign[rotation=0]", 1.25, 1e-6, true}, {"oak_sign[rotation=0]", 1.25, -1e-6, false}, {"oak_sign[rotation=0]", 1.25, -1e-8, true},
			{"oak_sign[rotation=4]", 0, 1.5, false}, {"oak_sign[rotation=4]", 0, -1.5, true}, {"oak_sign[rotation=4]", -1e-6, 1.25, true}, {"oak_sign[rotation=4]", 1e-6, -1.25, false}, {"oak_sign[rotation=4]", -1e-8, 1.25, false},
			{"oak_sign[rotation=8]", 1.5, 0, true}, {"oak_sign[rotation=8]", -1.5, 0, true}, {"oak_sign[rotation=8]", 0, 1.5, false}, {"oak_sign[rotation=8]", -1.25, 1e-6, false},
			{"oak_sign[rotation=12]", 0, 1.5, true}, {"oak_sign[rotation=12]", 0, -1.5, true}, {"oak_sign[rotation=12]", -1e-6, 1.25, false},
			{"oak_sign[rotation=2]", -1.5, 1.5, true}, {"oak_sign[rotation=6]", 1.5, 1.5, false}, {"oak_sign[rotation=10]", 1.5, 1.5, true}, {"oak_sign[rotation=14]", -1.5, 1.5, true},
			{"oak_sign[rotation=3]", 1.5, 0, false}, {"oak_sign[rotation=13]", 0, 1.5, true},
			{"oak_wall_sign[facing=north]", 1.5, 0, true}, {"oak_wall_sign[facing=north]", 1.5, 0.43, true}, {"oak_wall_sign[facing=north]", 1.5, 0.4374, true}, {"oak_wall_sign[facing=north]", 1.5, 0.4376, false},
			{"oak_wall_sign[facing=north]", 1.5, 0.4375, true}, {"oak_wall_sign[facing=north]", -1.5, 0.4375, false}, {"oak_wall_sign[facing=south]", -1.5, -0.4375, true}, {"oak_wall_sign[facing=south]", 1.5, -0.44, false},
			{"oak_wall_sign[facing=west]", 0.4, 1.5, true}, {"oak_wall_sign[facing=west]", 0.4375, 1.5, false}, {"oak_wall_sign[facing=west]", 0.4375, -1.5, true}, {"oak_wall_sign[facing=east]", -0.4375, 1.5, true}, {"oak_wall_sign[facing=east]", -0.45, 1.5, false},
			{"oak_hanging_sign[rotation=8]", -1.5, 0, true}, {"oak_hanging_sign[rotation=8,attached=true]", -1.5, 0, true}, {"oak_hanging_sign[rotation=4]", 0, 1.5, false}, {"oak_hanging_sign[rotation=12]", 0, -1.5, true},
			{"oak_wall_hanging_sign[facing=north]", 1.5, 0, true}, {"oak_wall_hanging_sign[facing=north]", -1.5, 0, false}, {"oak_wall_hanging_sign[facing=north]", 1.25, 1e-6, false}, {"oak_wall_hanging_sign[facing=south]", -1.5, 0, true},
			{"oak_wall_hanging_sign[facing=east]", 0, -1.5, true}, {"oak_wall_hanging_sign[facing=west]", 0, 1.5, false}, {"oak_wall_hanging_sign[facing=west]", 0, -1.5, true},
		} {
			if name, _, _ := strings.Cut(c.sign, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue // of the facts made by hand
			}
			who := block.Middle(at)
			who.X, who.Z = who.X+c.x, who.Z+c.z
			if s.l.facingFront(at, s.state(c.sign), who) != c.front {
				t.Errorf("%s from %g, %g: front is not %t", c.sign, c.x, c.z, c.front)
			}
		}
	})
}

// TestPensOfSigns has who may write on a sign: who has its window open and stays near, or whom a plugin has chosen.
func TestPensOfSigns(t *testing.T) {
	s := newScene(t).floor()
	p, other := s.player(), s.player()
	at := p3(0, 1, 2)
	s.put(at, "oak_sign[rotation=8]")
	says := func() any { lines, _, _ := s.sign(at, "front_text"); return lines[0] }
	write := func(p *builder, line string) any {
		s.b.Write(p, &in.SignText{Pos: at, Front: true, Lines: [4]string{line}})
		return says()
	}
	p.click(at, geom.North)
	s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at).PutBool("is_waxed", false))
	if write(p, "one") != "one" {
		t.Error("new data take the pen away")
	}
	p.click(at, geom.North)
	s.run(1)
	if other.click(at, geom.North); len(other.windows) != 0 || write(other, "other") != "one" {
		t.Error("two write at the same time")
	}
	p.body.Body.Pos.Z = 2 - 8.47
	if s.run(1); s.b.Writer(s.l.Level, at) != p.body.UUID {
		t.Error("the pen is lost within reach")
	}
	p.body.Body.Pos.Z = 2 - 8.48
	s.run(1)
	p.body.Body.Pos.Z = 0.5
	if write(p, "back") != "one" {
		t.Error("a player writes who was far away in between")
	}
	if other.click(at, geom.North); len(other.windows) != 1 || write(other, "two") != "two" {
		t.Error("nobody else writes when the first is gone")
	}

	give := func(name string) bool {
		return s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at).Put(signPen, name))
	}
	if !give(p.body.UUID.String()) || s.b.Writer(s.l.Level, at) != p.body.UUID || s.b.EntityData(s.l.Level, at).Has(signPen) {
		t.Error("a plugin cannot choose who writes")
	}
	if write(other, "no") != "two" || write(p, "chosen") != "chosen" {
		t.Errorf("the sign says %v", says())
	}
	give(p.body.UUID.String())
	if !s.b.Lend(s.l.Level, at, entity.UUID{}) || write(p, "late") != "chosen" {
		t.Error("the pen cannot be taken back")
	}
	if s.b.Lend(s.l.Level, p3(3, 1, 3), p.body.UUID) || len(s.l.pens) != 0 {
		t.Error("the air has a pen")
	}
	give(p.body.UUID.String())
	if s.put(at, "air"); len(s.l.pens) != 0 {
		t.Error("the pen of a sign that is gone is kept")
	}
}
